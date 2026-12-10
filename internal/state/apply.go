package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

const stampLayout = "2006-01-02T15-04-05.000Z"

// step is one change as recorded in the journal: enough to finish it after a crash.
type step struct {
	Action  Action      `json:"action"`
	Path    string      `json:"path"`
	Mode    fs.FileMode `json:"mode,omitempty"`
	Content []byte      `json:"content,omitempty"`
	Before  string      `json:"before,omitempty"` // hash before; empty: absent
	After   string      `json:"after,omitempty"`  // hash after; empty: absent
	Backup  string      `json:"backup,omitempty"` // where the before-content is copied
	Link    string      `json:"link,omitempty"`   // target, for a symlink
	Keys    []Key       `json:"keys,omitempty"`   // the JSON keys recorded instead of the file

	do func() error // a Do change: applied in order, never journaled
}

type journal struct {
	Schema int    `json:"schema_version"`
	Steps  []step `json:"steps"`
}

// ErrInterrupted is returned by Apply when opts.Done closed between two steps.
var ErrInterrupted = errors.New("apply interrupted")

// Apply writes the plan through the intent journal (INV-7): it records every change with its
// before and target hashes, backs up and writes each file or link atomically, saves the
// manifest and then removes the journal. The caller holds the lock and has run Recover; a
// dry run prints the plan and never calls it. Each path appears once; a file change to a path that is a symlink
// is refused, and so is a JSONKey change, which Reconcile folds into its file. A Do change
// runs in its place in the order, outside the journal. If a write fails, a file changed since
// the plan was made, or opts.Done closes, Apply stops there: the changes already made stay
// recorded in the manifest, the rest are left undone, and the journal is removed, so the next
// command is not blocked by it.
func (pl Plan) Apply(m *Manifest, opts ApplyOptions) error {
	return pl.apply(m, opts, func(string) error { return nil })
}

// apply calls crashPoint after every durable step; tests return an error there to stop
// Apply as a crash would, without any cleanup.
func (pl Plan) apply(m *Manifest, opts ApplyOptions, crashPoint func(string) error) error {
	steps, err := pl.steps(m, opts)
	if err != nil {
		return err
	}
	journalPath := filepath.Join(m.dir, journalFile)
	if _, err := os.Lstat(journalPath); err == nil {
		// Recover runs first and removes it; one still here was left by a run Recover could not
		// finish, or appeared since.
		return msg.New("state.journal_pending", map[string]string{"path": journalPath})
	}
	if err := mkdirAll(m.dir, dirMode); err != nil {
		return err
	}
	b, err := json.Marshal(journal{Schema: stateSchema, Steps: journaled(steps)})
	if err != nil {
		return err
	}
	if err := WriteAtomic(journalPath, b, privateMode); err != nil {
		return err
	}
	if err := crashPoint("journal"); err != nil {
		return err
	}
	for _, s := range steps {
		if interrupted(opts.Done) {
			return m.halt(ErrInterrupted)
		}
		if s.do != nil {
			if err := s.do(); err != nil {
				return m.halt(err)
			}
			writes.Add(1)
			if err := crashPoint("do:" + s.Path); err != nil {
				return err
			}
			continue
		}
		if err := s.unchanged(); err != nil {
			return m.stop(s, false, err)
		}
		if s.Backup != "" {
			if err := s.backup(true); err != nil {
				return m.stop(s, false, err)
			}
			if err := crashPoint("backup:" + s.Path); err != nil {
				return err
			}
		}
		if err := s.write(); err != nil {
			return m.stop(s, true, err)
		}
		if err := crashPoint("write:" + s.Path); err != nil {
			return err
		}
		m.record(s)
	}
	if err := m.Save(); err != nil {
		return err
	}
	if err := crashPoint("manifest"); err != nil {
		return err
	}
	return removeJournal(m.dir)
}

// stop ends an Apply that failed at step s with cause: when s was being written, it records
// s too if the write landed before the error. Then it saves the manifest and removes the
// journal. If the manifest cannot be saved, the journal stays for Recover to finish.
func (m *Manifest) stop(s step, writing bool, cause error) error {
	if writing && s.landed() {
		m.record(s)
	}
	return m.halt(cause)
}

// halt saves the manifest and removes the journal, then returns cause.
func (m *Manifest) halt(cause error) error {
	if err := m.Save(); err != nil {
		return errors.Join(cause, err)
	}
	if err := removeJournal(m.dir); err != nil {
		return errors.Join(cause, err)
	}
	return cause
}

// landed reports whether the write of s reached the disk: the content is at its target hash
// and, for a change of mode only, where the hash cannot tell, the mode is the target mode.
func (s step) landed() bool {
	current, err := hashFile(s.Path)
	if err != nil || current != s.After {
		return false
	}
	if s.After != s.Before || s.Link != "" {
		return true
	}
	fi, err := os.Lstat(s.Path)
	return err == nil && fi.Mode().Perm() == s.Mode.Perm()
}

// unchanged checks that the file still holds the content the plan was made from, so a save
// by the user's editor during the run is not backed up wrongly or overwritten.
func (s step) unchanged() error {
	current, err := hashFile(s.Path)
	if err != nil {
		return err
	}
	if current != s.Before {
		return msg.New("state.file_changed", map[string]string{"path": s.Path})
	}
	return nil
}

// steps validates the plan and turns it into journal steps with hashes and backup paths.
func (pl Plan) steps(m *Manifest, opts ApplyOptions) ([]step, error) {
	if opts.Stamp.IsZero() {
		return nil, errors.New("apply needs a stamp to name the backup directory")
	}
	backupRoot := filepath.Join(m.dir, backupsDir, opts.Stamp.UTC().Format(stampLayout))
	steps := make([]step, 0, len(pl))
	seen := make(map[string]bool, len(pl))
	for _, c := range pl {
		switch {
		case !cleanAbs(c.Path):
			// Recover accepts only this form; anything else would leave a journal no later
			// run could finish.
			return nil, fmt.Errorf("change path %q is not absolute and clean", c.Path)
		case c.JSONKey != "":
			return nil, fmt.Errorf("change to %s: a JSON key must go through Reconcile", c.Path)
		case c.Action != ActionCreate && c.Action != ActionModify && c.Action != ActionDelete:
			return nil, fmt.Errorf("change to %s: unknown action %q", c.Path, c.Action)
		case seen[c.Path]:
			// A second change would back up the first one's output over the original backup.
			return nil, fmt.Errorf("plan changes %s twice", c.Path)
		}
		seen[c.Path] = true
		if c.Do != nil {
			steps = append(steps, step{Action: c.Action, Path: c.Path, do: c.Do})
			continue
		}
		if fi, err := os.Lstat(c.Path); err == nil && fi.Mode()&fs.ModeSymlink != 0 &&
			c.Action != ActionDelete && c.Symlink == "" {
			// The rename would replace the link, not write the file it points to.
			return nil, msg.New("state.symlink", map[string]string{"path": c.Path})
		}
		before, err := hashFile(c.Path)
		if err != nil {
			return nil, err
		}
		if c.Planned && before != c.Before {
			return nil, msg.New("state.file_changed", map[string]string{"path": c.Path})
		}
		s := step{Action: c.Action, Path: c.Path, Before: before, Keys: c.Keys}
		switch {
		case c.Action == ActionDelete:
		case c.Symlink != "":
			s.Link, s.After = c.Symlink, linkHash(c.Symlink)
		default:
			s.Content, s.Mode, s.After = c.Content, c.Mode.Perm(), hashOf(c.Content)
			if s.Mode == 0 {
				s.Mode = privateMode
			}
		}
		// Back up what squadrn did not write itself; its own content can be regenerated. A file
		// of merged keys is the user's: squadrn changes only its keys, which the manifest holds.
		if before != "" && len(c.Keys) == 0 && m.entry(c.Path).After != before {
			s.Backup = filepath.Join(backupRoot, strings.TrimPrefix(c.Path, string(os.PathSeparator)))
		}
		steps = append(steps, s)
	}
	return steps, nil
}

// backup copies the current file to s.Backup, keeping its mode. Without overwrite an
// existing backup is kept: Recover may repeat a step whose backup was already written.
func (s step) backup(overwrite bool) error {
	if !overwrite {
		if _, err := os.Lstat(s.Backup); err == nil {
			return nil
		}
	}
	cur, err := readCurrent(s.Path)
	if err != nil {
		return err
	}
	// A save between the check and this read would put the user's new content in the backup
	// under the old hash, and uninstall would later restore the wrong file.
	if cur.hash() != s.Before || cur.dir {
		return msg.New("state.file_changed", map[string]string{"path": s.Path})
	}
	if err := mkdirAll(filepath.Dir(s.Backup), dirMode); err != nil {
		return err
	}
	if cur.link {
		return Link(s.Backup, cur.target)
	}
	return WriteAtomic(s.Backup, cur.data, cur.mode)
}

func (s step) write() error {
	if s.Action == ActionDelete {
		err := os.Remove(s.Path)
		if errors.Is(err, fs.ErrNotExist) {
			return nil // already absent: nothing to make durable
		}
		if err != nil {
			return deleteErr(s.Path, err)
		}
		writes.Add(1)
		return syncDir(filepath.Dir(s.Path))
	}
	if s.Link != "" {
		return Link(s.Path, s.Link)
	}
	if err := mkdirAll(filepath.Dir(s.Path), dirMode); err != nil {
		return err
	}
	return WriteAtomic(s.Path, s.Content, s.Mode)
}

// journaled leaves out the Do steps, which the journal cannot repeat.
func journaled(steps []step) []step {
	out := make([]step, 0, len(steps))
	for _, s := range steps {
		if s.do == nil {
			out = append(out, s)
		}
	}
	return out
}

func interrupted(done <-chan struct{}) bool {
	select {
	case <-done:
		return true
	default:
		return false
	}
}

// readWithMode reads a file and its permission bits from one open file, so both describe the
// same file even if it is replaced meanwhile.
func readWithMode(path string) ([]byte, fs.FileMode, error) {
	f, err := os.Open(path) //nolint:gosec // path is a file named in squadrn's own plan or journal
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = f.Close() }()
	fi, err := f.Stat()
	if err != nil {
		return nil, 0, err
	}
	b, err := io.ReadAll(f)
	return b, fi.Mode().Perm(), err
}

func removeJournal(stateDir string) error {
	path := filepath.Join(stateDir, journalFile)
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return deleteErr(path, err)
	}
	return syncDir(stateDir)
}
