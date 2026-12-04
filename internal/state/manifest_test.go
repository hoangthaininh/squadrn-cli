package state

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

func TestLoadManifest_MissingIsEmpty(t *testing.T) {
	m, err := LoadManifest(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Entries) != 0 {
		t.Fatalf("Entries = %v, want none", m.Entries)
	}
}

// INV-4: the same entries save to the same bytes, whatever order they were recorded in.
func TestManifest_SaveIsDeterministic(t *testing.T) {
	a := Entry{Path: "/b", Action: EntryCreated, After: "sha256:2"}
	b := Entry{Path: "/a", Action: EntryModified, Before: "sha256:0", After: "sha256:1", Backup: "/s/backups/x/a"}
	dir1, dir2 := t.TempDir(), t.TempDir()
	m1 := &Manifest{dir: dir1, Entries: []Entry{a, b}}
	m2 := &Manifest{dir: dir2, Entries: []Entry{b, a}}

	if err := m1.Save(); err != nil {
		t.Fatal(err)
	}
	if err := m2.Save(); err != nil {
		t.Fatal(err)
	}

	got1 := readString(t, filepath.Join(dir1, manifestFile))
	got2 := readString(t, filepath.Join(dir2, manifestFile))
	if got1 != got2 {
		t.Fatalf("manifests differ:\n%s\n%s", got1, got2)
	}
	loaded, err := LoadManifest(dir1)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Entries) != 2 || loaded.Entries[0].Path != "/a" {
		t.Fatalf("loaded entries = %+v, want sorted by path", loaded.Entries)
	}
	if mode := stat(t, filepath.Join(dir1, manifestFile)).Mode().Perm(); mode != 0o600 {
		t.Fatalf("manifest mode = %v, want 0600", mode)
	}
}

func TestLoadManifest_UnreadableIsStateInvalid(t *testing.T) {
	tests := map[string]string{
		"not JSON":       "{",
		"newer schema":   `{"schema_version": 99, "entries": []}`,
		"unknown action": `{"schema_version": 1, "entries": [{"path": "/a", "action": "moved"}]}`,
	}
	for name, content := range tests {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, manifestFile), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}

			_, err := LoadManifest(dir)

			var me *msg.Error
			if !errors.As(err, &me) || me.Code != "state.invalid" {
				t.Fatalf("LoadManifest() error = %v, want state.invalid", err)
			}
		})
	}
}
