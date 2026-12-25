package state

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// SelectionFile records, per machine, the account sqd use picked from a workspace's pool,
// by workspace and agent; it never changes the profile (ADR 0039).
const SelectionFile = "selected.json"

// maxSelection bounds what is read of the selection file, which the shim reads on every run.
const maxSelection = 1 << 20

// Selection maps a workspace name to the account picked for each agent there.
type Selection map[string]map[string]string

// SelectionPath is the selection file in stateDir.
func SelectionPath(stateDir string) string {
	return filepath.Join(stateDir, SelectionFile)
}

// ReadSelection returns the selection of this machine, empty when there is none. A file that
// is not a selection is state.invalid: guessing could run an agent on an account nobody
// picked.
func ReadSelection(stateDir string) (Selection, error) {
	path := SelectionPath(stateDir)
	b, err := os.ReadFile(path) //nolint:gosec // squadrn's own state file
	if errors.Is(err, fs.ErrNotExist) {
		return Selection{}, nil
	}
	if err != nil {
		return nil, readErr(path, err)
	}
	if len(b) > maxSelection {
		return nil, invalid(path)
	}
	var s Selection
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, invalid(path)
	}
	if s == nil {
		s = Selection{}
	}
	return s, nil
}

// DropSelection forgets account as the pick of agent in each of workspaces where it still is
// one. It takes the state lock, waiting at most wait.
func DropSelection(stateDir, agent, account string, workspaces []string, wait time.Duration) error {
	release, err := Lock(stateDir, wait)
	if err != nil {
		return err
	}
	defer release()
	sel, err := ReadSelection(stateDir)
	if err != nil {
		return err
	}
	changed := false
	for _, ws := range workspaces {
		if sel[ws][agent] == account {
			delete(sel[ws], agent)
			changed = true
		}
	}
	if !changed {
		return nil
	}
	return WriteSelection(stateDir, sel)
}

// WriteSelection replaces the selection of this machine; an empty one removes the file.
func WriteSelection(stateDir string, s Selection) error {
	for ws, agents := range s {
		if len(agents) == 0 {
			delete(s, ws)
		}
	}
	path := SelectionPath(stateDir)
	if len(s) == 0 {
		err := os.Remove(path)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return deleteErr(path, err)
		}
		writes.Add(1)
		return syncDir(stateDir)
	}
	if err := mkdirAll(stateDir, dirMode); err != nil {
		return err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	if err := enc.Encode(s); err != nil {
		return writeErr(path, err)
	}
	return WriteAtomic(path, buf.Bytes(), privateMode)
}
