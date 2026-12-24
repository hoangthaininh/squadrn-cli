package state

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// The approved snapshot is the copy of squadrn.toml that the shim, the launcher and every
// hook read: sync writes it from the content a person approved, never from the profile
// folder as it is (ADR 0037). Each profile folder has its own, so pointing squadrn at
// another folder needs a sync before anything runs on it.
const (
	snapshotRoot   = "approved"
	SnapshotFile   = "squadrn.toml"
	snapshotAgents = "AGENTS.md"
	snapshotCommit = "commit"
	maxCommitFile  = 256
)

// SnapshotDir is the folder of the approved snapshot of the profile in profileDir: one per
// folder, named by a hash of its path so the shim finds it without reading anything else.
func SnapshotDir(stateDir, profileDir string) string {
	sum := sha256.Sum256([]byte(filepath.Clean(profileDir)))
	return filepath.Join(stateDir, snapshotRoot, hex.EncodeToString(sum[:8]))
}

// SnapshotPath is the approved squadrn.toml of the profile in profileDir.
func SnapshotPath(stateDir, profileDir string) string {
	return filepath.Join(SnapshotDir(stateDir, profileDir), SnapshotFile)
}

// WriteSnapshot records s as the approved profile of profileDir. The commit goes last: a crash
// in between leaves an older one, which doctor reports and the next sync replaces, never a
// commit that claims content the snapshot does not hold.
func WriteSnapshot(stateDir, profileDir string, s Snapshot) error {
	dir := SnapshotDir(stateDir, profileDir)
	if err := mkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := WriteAtomic(filepath.Join(dir, SnapshotFile), s.Data, 0o600); err != nil {
		return err
	}
	agents := filepath.Join(dir, snapshotAgents)
	if s.Instructions != nil {
		if err := WriteAtomic(agents, s.Instructions, 0o600); err != nil {
			return err
		}
	} else if err := os.Remove(agents); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return deleteErr(agents, err)
	}
	return WriteAtomic(filepath.Join(dir, snapshotCommit), []byte(s.Commit+"\n"), 0o600)
}

// Snapshot is the approved profile.
type Snapshot struct {
	Data         []byte // squadrn.toml
	Instructions []byte // AGENTS.md, nil when the profile has none; only sync reads it (ADR 0058)
	Commit       string // the profile commit it comes from; "" without a trusted commit
}

// Holds reports whether s and o have the same files, whatever their commits.
func (s Snapshot) Holds(o Snapshot) bool {
	return bytes.Equal(s.Data, o.Data) && bytes.Equal(s.Instructions, o.Instructions) &&
		(s.Instructions == nil) == (o.Instructions == nil)
}

// ReadSnapshot returns the approved snapshot of profileDir; ok is false when there is none.
func ReadSnapshot(stateDir, profileDir string) (s Snapshot, ok bool, err error) {
	dir := SnapshotDir(stateDir, profileDir)
	path := filepath.Join(dir, SnapshotFile)
	s.Data, err = os.ReadFile(path) //nolint:gosec // squadrn's own state file
	if errors.Is(err, fs.ErrNotExist) {
		return Snapshot{}, false, nil
	}
	if err != nil {
		return Snapshot{}, false, readErr(path, err)
	}
	agents := filepath.Join(dir, snapshotAgents)
	s.Instructions, err = os.ReadFile(agents) //nolint:gosec // squadrn's own state file
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Snapshot{}, false, readErr(agents, err)
	}
	commitPath := filepath.Join(dir, snapshotCommit)
	f, err := os.Open(commitPath) //nolint:gosec // squadrn's own state file
	if errors.Is(err, fs.ErrNotExist) {
		return s, true, nil
	}
	if err != nil {
		return Snapshot{}, false, readErr(commitPath, err)
	}
	defer func() { _ = f.Close() }()
	line, _ := bufio.NewReader(io.LimitReader(f, maxCommitFile)).ReadString('\n')
	s.Commit = strings.TrimSpace(line)
	return s, true, nil
}
