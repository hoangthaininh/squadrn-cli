package usage

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
)

const (
	dirName = "usage"
	// rewriteAfter is how long the same values may stand before the file is written again
	// only to move ObservedAt: Claude Code runs the status line after every message.
	rewriteAfter = 60 * time.Second
	maxFile      = 64 << 10
	fileMode     = 0o600
	dirMode      = 0o700
)

// Store is the folder of readings under squadrn's state folder, one <account>.json each.
type Store struct{ dir string }

// NewStore is the store of readings under stateDir.
func NewStore(stateDir string) Store { return Store{dir: filepath.Join(stateDir, dirName)} }

// Dir is the folder the readings live in.
func (s Store) Dir() string { return s.dir }

// Record keeps r as the account's latest reading, and reports whether it wrote. It skips
// the write when the stored reading has the same values and is less than a minute older,
// so the status line, which runs after every message, does not write each time. An
// account name that could not name a profile account is refused.
func (s Store) Record(r Reading) (bool, error) {
	if !profile.ValidName(r.Account) || r.Empty() {
		return false, nil
	}
	if old, ok, err := s.Load(r.Account); err == nil && ok && old.sameWindows(r) &&
		r.ObservedAt.Sub(old.ObservedAt) < rewriteAfter && !r.ObservedAt.Before(old.ObservedAt) {
		return false, nil
	}
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return false, err
	}
	if err := state.MkdirAll(s.dir, dirMode); err != nil {
		return false, err
	}
	if err := state.WriteAtomic(s.path(r.Account), append(data, '\n'), fileMode); err != nil {
		return false, err
	}
	return true, nil
}

// Load returns the latest reading of account; ok is false when there is none. A file that
// cannot be read as a reading counts as none: it is only ever a cache.
func (s Store) Load(account string) (Reading, bool, error) {
	if !profile.ValidName(account) {
		return Reading{}, false, nil
	}
	f, err := os.Open(s.path(account))
	if errors.Is(err, fs.ErrNotExist) {
		return Reading{}, false, nil
	}
	if err != nil {
		return Reading{}, false, msg.IOError(msg.Text("io.read", nil), s.path(account), err)
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxFile))
	if err != nil {
		return Reading{}, false, msg.IOError(msg.Text("io.read", nil), s.path(account), err)
	}
	var r Reading
	if json.Unmarshal(data, &r) != nil || r.Account != account {
		return Reading{}, false, nil
	}
	return r, true, nil
}

// All returns every reading in the store by account.
func (s Store) All() (map[string]Reading, error) {
	entries, err := os.ReadDir(s.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]Reading{}, nil
	}
	if err != nil {
		return nil, msg.IOError(msg.Text("io.read", nil), s.dir, err)
	}
	out := map[string]Reading{}
	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok || !e.Type().IsRegular() {
			continue
		}
		r, ok, err := s.Load(name)
		if err != nil {
			return nil, err
		}
		if ok {
			out[name] = r
		}
	}
	return out, nil
}

func (s Store) path(account string) string { return filepath.Join(s.dir, account+".json") }
