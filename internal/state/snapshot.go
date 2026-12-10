package state

import (
	"bufio"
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

// WriteSnapshot records data as the approved profile of profileDir, and commit as the
// profile commit it comes from ("" for a profile with no trusted commit). The profile goes
// first: a crash in between leaves an older commit, which doctor reports and the next sync
// replaces, never a commit that claims content it does not hold.
func WriteSnapshot(stateDir, profileDir string, data []byte, commit string) error {
	dir := SnapshotDir(stateDir, profileDir)
	if err := mkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := WriteAtomic(filepath.Join(dir, SnapshotFile), data, 0o600); err != nil {
		return err
	}
	return WriteAtomic(filepath.Join(dir, snapshotCommit), []byte(commit+"\n"), 0o600)
}

// Snapshot is what ReadSnapshot found: the approved profile and the commit it came from.
type Snapshot struct {
	Data   []byte
	Commit string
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
