package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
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
}

type journal struct {
	Schema int    `json:"schema_version"`
	Steps  []step `json:"steps"`
}

// Apply writes the plan through the intent journal (INV-7): it records every change with its
// before and target hashes, backs up and writes each file atomically, saves the manifest and
// then removes the journal. The caller holds the lock and has run Recover. With DryRun it
// only validates. Each path appears once; JSON keys, symlinks and paths that are symlinks are
// not supported yet.
func (pl Plan) Apply(m *Manifest, opts ApplyOptions) error {
	return pl.apply(m, opts, func(string) error { return nil })
}

// apply calls crashPoint after every durable step; tests return an error there to stop
// Apply as a crash would, without any cleanup.
func (pl Plan) apply(m *Manifest, opts ApplyOptions, crashPoint func(string) error) error {
	steps, err := pl.steps(m, opts)
	if err != nil || opts.DryRun {
		return err
	}
	journalPath := filepath.Join(m.dir, journalFile)
	if _, err := os.Lstat(journalPath); err == nil {
		return fmt.Errorf("%s is left from an interrupted run; recover it first", journalPath)
	}
	if err := os.MkdirAll(m.dir, dirMode); err != nil {
		return err
	}
	b, err := json.Marshal(journal{Schema: stateSchema, Steps: steps})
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
		if s.Backup != "" {
			if err := s.backup(true); err != nil {
				return err
			}
			if err := crashPoint("backup:" + s.Path); err != nil {
				return err
			}
		}
		if err := s.write(); err != nil {
			return err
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
		case !filepath.IsAbs(c.Path):
			return nil, fmt.Errorf("change path %q is not absolute", c.Path)
		case c.JSONKey != "" || c.Symlink != "":
			return nil, fmt.Errorf("change to %s: JSON keys and symlinks are not supported yet", c.Path)
		case c.Action != ActionCreate && c.Action != ActionModify && c.Action != ActionDelete:
			return nil, fmt.Errorf("change to %s: unknown action %q", c.Path, c.Action)
		case seen[c.Path]:
			// A second change would back up the first one's output over the original backup.
			return nil, fmt.Errorf("plan changes %s twice", c.Path)
		}
		seen[c.Path] = true
		if fi, err := os.Lstat(c.Path); err == nil && fi.Mode()&fs.ModeSymlink != 0 {
			// Hashes and backups follow the link while the rename would replace it.
			return nil, fmt.Errorf("change to %s: the path is a symlink, which is not supported yet", c.Path)
		}
		before, err := hashFile(c.Path)
		if err != nil {
			return nil, err
		}
		s := step{Action: c.Action, Path: c.Path, Before: before}
		if c.Action != ActionDelete {
			s.Content, s.Mode, s.After = c.Content, c.Mode, hashOf(c.Content)
			if s.Mode == 0 {
				s.Mode = privateMode
			}
		}
		// Back up what squadrn did not write itself; its own content can be regenerated.
		if before != "" && m.entry(c.Path).After != before {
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
	b, err := os.ReadFile(s.Path)
	if err != nil {
		return err
	}
	fi, err := os.Stat(s.Path)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.Backup), dirMode); err != nil {
		return err
	}
	return WriteAtomic(s.Backup, b, fi.Mode().Perm())
}

func (s step) write() error {
	if s.Action == ActionDelete {
		err := os.Remove(s.Path)
		if errors.Is(err, fs.ErrNotExist) {
			return nil // already absent: nothing to make durable
		}
		if err != nil {
			return err
		}
		return syncDir(filepath.Dir(s.Path))
	}
	if err := os.MkdirAll(filepath.Dir(s.Path), dirMode); err != nil {
		return err
	}
	return WriteAtomic(s.Path, s.Content, s.Mode)
}

func removeJournal(stateDir string) error {
	if err := os.Remove(filepath.Join(stateDir, journalFile)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return syncDir(stateDir)
}
