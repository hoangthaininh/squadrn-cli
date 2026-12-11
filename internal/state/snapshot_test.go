package state

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSnapshot_RoundTripPerProfileFolder(t *testing.T) {
	stateDir := t.TempDir()
	a, b := "/home/you/.config/squadrn/profile", "/home/you/shared"
	if _, ok, err := ReadSnapshot(stateDir, a); ok || err != nil {
		t.Fatalf("no snapshot yet: ok=%v err=%v", ok, err)
	}
	if err := WriteSnapshot(stateDir, a, []byte("schema = 1\n"), "abc123"); err != nil {
		t.Fatal(err)
	}
	s, ok, err := ReadSnapshot(stateDir, a)
	if !ok || err != nil || string(s.Data) != "schema = 1\n" || s.Commit != "abc123" {
		t.Fatalf("read back %q %q ok=%v err=%v", s.Data, s.Commit, ok, err)
	}
	if _, ok, _ := ReadSnapshot(stateDir, b); ok {
		t.Error("another profile folder shares the snapshot")
	}
	if SnapshotPath(stateDir, a+"/") != SnapshotPath(stateDir, a) {
		t.Error("a trailing slash names another snapshot")
	}
	fi, err := os.Stat(SnapshotPath(stateDir, a))
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("snapshot mode: %v %v", fi, err)
	}
	if fi, err := os.Stat(filepath.Dir(SnapshotPath(stateDir, a))); err != nil || fi.Mode().Perm() != 0o700 {
		t.Errorf("snapshot folder mode: %v %v", fi, err)
	}
	// A profile without a trusted commit records none.
	if err := WriteSnapshot(stateDir, a, []byte("schema = 1\n# local\n"), ""); err != nil {
		t.Fatal(err)
	}
	if s, _, _ := ReadSnapshot(stateDir, a); s.Commit != "" || string(s.Data) != "schema = 1\n# local\n" {
		t.Errorf("local snapshot = %q %q", s.Data, s.Commit)
	}
}
