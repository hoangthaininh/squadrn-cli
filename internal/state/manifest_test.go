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
	dir1, dir2 := t.TempDir(), t.TempDir()
	a := Entry{Path: "/b", Action: EntryCreated, After: hashOf([]byte("2"))}
	b := Entry{Path: "/a", Action: EntryModified, Before: hashOf([]byte("0")), After: hashOf([]byte("1")), Backup: filepath.Join(dir1, backupsDir, "x", "a")}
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
		"not JSON":                  "{",
		"newer schema":              `{"schema_version": 99, "entries": []}`,
		"unknown action":            `{"schema_version": 1, "entries": [{"path": "/a", "action": "moved"}]}`,
		"relative path":             `{"schema_version": 1, "entries": [{"path": "a", "action": "created"}]}`,
		"bad hash":                  `{"schema_version": 1, "entries": [{"path": "/a", "action": "created", "after": "md5:00"}]}`,
		"duplicate path":            `{"schema_version": 1, "entries": [{"path": "/a", "action": "created"}, {"path": "/a", "action": "created"}]}`,
		"trailing data":             `{"schema_version": 1, "entries": []} {`,
		"unclean path":              `{"schema_version": 1, "entries": [{"path": "/a/../b", "action": "created"}]}`,
		"created with a before":     `{"schema_version": 1, "entries": [{"path": "/a", "action": "created", "before": "` + hashOf(nil) + `"}]}`,
		"modified without a before": `{"schema_version": 1, "entries": [{"path": "/a", "action": "modified"}]}`,
		// uninstall restores from Backup, so it must stay inside squadrn's backups
		"backup outside the backups": `{"schema_version": 1, "entries": [{"path": "/a", "action": "modified", "before": "` + hashOf(nil) + `", "backup": "/etc/passwd"}]}`,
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

// INV-4: an empty manifest has one spelling, however it became empty.
func TestManifest_EmptySavesAsEmptyList(t *testing.T) {
	for _, entries := range [][]Entry{nil, {}} {
		dir := t.TempDir()
		if err := (&Manifest{dir: dir, Entries: entries}).Save(); err != nil {
			t.Fatal(err)
		}
		if got := readString(t, filepath.Join(dir, manifestFile)); got != "{\n  \"schema_version\": 1,\n  \"entries\": []\n}\n" {
			t.Fatalf("manifest = %q", got)
		}
	}
}
