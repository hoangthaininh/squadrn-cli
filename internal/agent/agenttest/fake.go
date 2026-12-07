package agenttest

import (
	"os"
	"path/filepath"
	"testing"
)

// Fake writes an executable shell script named name into a new folder and returns its
// path. The script runs body with $LOG naming a file in the same folder.
func Fake(t *testing.T, name, body string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, name)
	script := "#!/bin/sh\nLOG=" + filepath.Join(dir, "log") + "\n" + body + "\n"
	if err := os.WriteFile(path, []byte(script), 0o700); err != nil { //nolint:gosec // a test program
		t.Fatal(err)
	}
	return path
}

// Log returns what the fake at path wrote to $LOG, "" when it wrote nothing.
func Log(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(filepath.Dir(path), "log"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(data)
}

// Find returns a Host.Find that finds only the fake at path.
func Find(path string) func(string) (string, error) {
	return func(name string) (string, error) {
		if filepath.Base(path) != name {
			return "", os.ErrNotExist
		}
		return path, nil
	}
}
