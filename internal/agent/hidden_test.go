package agent

import (
	"os"
	"path/filepath"
	"testing"
)

// A sign-in file a session may not read is a device on Linux, one without access elsewhere. No file
// at all is an account that is signed out.
func TestHidden(t *testing.T) {
	dir := t.TempDir()
	there, locked := filepath.Join(dir, "there"), filepath.Join(dir, "locked")
	for path, mode := range map[string]os.FileMode{there: 0o600, locked: 0} {
		if err := os.WriteFile(path, []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
	}
	for path, want := range map[string]bool{there: false, locked: os.Geteuid() != 0, os.DevNull: true, filepath.Join(dir, "none"): false} {
		if got := Hidden(path); got != want {
			t.Errorf("%s: %v, want %v", path, got, want)
		}
	}
}
