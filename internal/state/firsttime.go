package state

import (
	"os"
	"path/filepath"
)

// FirstTime reports whether the hint called name is due for the first time on this machine, and
// notes it in the state folder. When it cannot note it, it is not: better never than every time.
func FirstTime(stateDir, name string) bool {
	dir := filepath.Join(stateDir, "hinted")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return false
	}
	f, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) //nolint:gosec // squadrn's own state
	if err != nil {
		return false
	}
	return f.Close() == nil
}
