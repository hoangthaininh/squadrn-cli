package session

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
)

const (
	dirName  = "sessions"
	maxFile  = 64 << 10
	fileMode = 0o600
	dirMode  = 0o700
)

// idPattern is a session id as Claude Code writes it, a UUID. Anything else is refused, so a
// session id read from hook input can never name a file outside the folder.
var idPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// ValidID reports whether id can name a session file.
func ValidID(id string) bool { return idPattern.MatchString(id) }

// Store is the folder of session files in squadrn's state directory.
type Store struct{ dir string }

// NewStore is the store in stateDir.
func NewStore(stateDir string) Store { return Store{dir: filepath.Join(stateDir, dirName)} }

// Dir is the folder of the store.
func (s Store) Dir() string { return s.dir }

func (s Store) path(id string) string { return filepath.Join(s.dir, id+".json") }

// Load returns the stored session id; ok is false when there is none. A file that cannot be
// read as a session counts as none.
func (s Store) Load(id string) (Session, bool, error) {
	if !ValidID(id) {
		return Session{}, false, nil
	}
	f, err := os.Open(s.path(id))
	if errors.Is(err, fs.ErrNotExist) {
		return Session{}, false, nil
	}
	if err != nil {
		return Session{}, false, msg.IOError(msg.Text("io.read", nil), s.path(id), err)
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxFile))
	if err != nil {
		return Session{}, false, msg.IOError(msg.Text("io.read", nil), s.path(id), err)
	}
	var out Session
	if json.Unmarshal(data, &out) != nil || out.ID != id {
		return Session{}, false, nil
	}
	return out, true, nil
}

// lockWait is how long Update waits for the hooks of other sessions, which hold the lock for
// one small write each.
const lockWait = 2 * time.Second

// Update changes the stored session id with change, which returns the new one and whether to
// write it. Hooks of one session may run side by side, as Codex's do, so it holds a lock: a
// late one must not write over what it did not see. Without the lock in time it goes on, since a
// session's hook never fails over a record.
func (s Store) Update(id string, change func(old Session, stored bool) (Session, bool)) error {
	if !ValidID(id) {
		return nil
	}
	if release, err := state.Lock(s.dir, lockWait); err == nil {
		defer release()
	}
	old, stored, err := s.Load(id)
	if err != nil {
		return err
	}
	if sess, write := change(old, stored); write {
		return s.Save(sess)
	}
	return nil
}

// Save writes sess as its file.
func (s Store) Save(sess Session) error {
	if !ValidID(sess.ID) {
		return nil
	}
	data, err := json.MarshalIndent(sess, "", "  ")
	if err != nil {
		return err
	}
	if err := state.MkdirAll(s.dir, dirMode); err != nil {
		return err
	}
	return state.WriteAtomic(s.path(sess.ID), append(data, '\n'), fileMode)
}

// List returns every stored session, in no order.
func (s Store) List() ([]Session, error) {
	entries, err := os.ReadDir(s.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, msg.IOError(msg.Text("io.read", nil), s.dir, err)
	}
	var out []Session
	for _, e := range entries {
		id, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok || !e.Type().IsRegular() {
			continue
		}
		sess, ok, err := s.Load(id)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, sess)
		}
	}
	return out, nil
}

// Prune deletes the files of sessions that ended, or went stale, more than PruneAfter
// before now, and returns how many it deleted.
func (s Store) Prune(now time.Time, mtime func(string) (time.Time, bool)) (int, error) {
	list, err := s.List()
	if err != nil {
		return 0, err
	}
	n := 0
	for _, sess := range list {
		if now.Sub(sess.LastSign(mtime)) < PruneAfter || (sess.State != Ended && !sess.Stale(now, mtime)) {
			continue
		}
		if err := os.Remove(s.path(sess.ID)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return n, msg.IOError(msg.Text("io.delete", nil), s.path(sess.ID), err)
		}
		n++
	}
	return n, nil
}

// FileMtime is the modification time of path, for LastSign.
func FileMtime(path string) (time.Time, bool) {
	fi, err := os.Stat(path)
	if err != nil {
		return time.Time{}, false
	}
	return fi.ModTime(), true
}
