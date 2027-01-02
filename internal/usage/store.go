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
	seen := r
	current := func() bool {
		old, ok, err := s.Load(r.Account)
		if err != nil || !ok {
			return false
		}
		r = carryLimit(old, seen)
		return old.sameWindows(r) && sameLimit(old, r) &&
			r.ObservedAt.Sub(old.ObservedAt) < rewriteAfter && !r.ObservedAt.Before(old.ObservedAt)
	}
	if current() { // the usual case, without the lock
		return false, nil
	}
	defer s.lock()()
	if current() {
		return false, nil
	}
	if err := s.write(r); err != nil {
		return false, err
	}
	return true, nil
}

// MarkLimited records that a session of account stopped on a rate limit at now, and
// returns the reading as written, with the window it blames, "" when no reading tells
// (ADR 0046). An account with no reading yet gets one with no window.
func (s Store) MarkLimited(account string, now time.Time) (Reading, string, error) {
	if !profile.ValidName(account) {
		return Reading{}, "", nil
	}
	defer s.lock()()
	r, ok, err := s.Load(account)
	if err != nil {
		return Reading{}, "", err
	}
	if !ok {
		r = Reading{Account: account, Agent: "claude"}
	}
	until, window := r.limitEnd(now)
	r.LimitedSince, r.LimitedUntil = now.UTC().Truncate(time.Second), until
	return r, window, s.write(r)
}

// MarkRefused records that Claude Code refused account at now with err, one of the Refused constants.
func (s Store) MarkRefused(account, err string, now time.Time) error {
	return s.setRefusal(account, err, now.UTC().Truncate(time.Second))
}

// ClearRefused forgets a refusal of account: a turn succeeded, or the user signed in again.
func (s Store) ClearRefused(account string) error {
	// Every turn of every session asks, so look before taking the lock.
	if r, ok, err := s.Load(account); err != nil || !ok || r.Refused == "" {
		return err
	}
	return s.setRefusal(account, "", time.Time{})
}

func (s Store) setRefusal(account, reason string, since time.Time) error {
	if !profile.ValidName(account) {
		return nil
	}
	defer s.lock()()
	r, ok, err := s.Load(account)
	if err != nil {
		return err
	}
	if !ok {
		r = Reading{Account: account, Agent: "claude"}
	}
	if r.Refused == reason {
		return nil // the first time says since when
	}
	r.Refused, r.RefusedSince = reason, since
	return s.write(r)
}

func sameLimit(a, b Reading) bool {
	return a.LimitedSince.Equal(b.LimitedSince) && a.LimitedUntil.Equal(b.LimitedUntil)
}

// lock keeps the status line of one session from writing over the limit another session just
// hit. A reading is only a cache: without the lock in time the caller goes on.
func (s Store) lock() (release func()) {
	release, err := state.Lock(s.dir, lockWait)
	if err != nil {
		return func() {}
	}
	return release
}

// lockWait is short: the status line waits for it.
const lockWait = 200 * time.Millisecond

// write stores r as the account's file.
func (s Store) write(r Reading) error {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	if err := state.MkdirAll(s.dir, dirMode); err != nil {
		return err
	}
	return state.WriteAtomic(s.path(r.Account), append(data, '\n'), fileMode)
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
