package state

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

const unlineText = "# added by squadrn\nexport PATH=\"$HOME/shims:$PATH\"\n"

// TestRemoveLine appends with AppendLine and takes the text out again: the file comes back
// byte for byte, whatever its last line looked like, and edits made since stay.
func TestRemoveLine(t *testing.T) {
	tests := []struct {
		name, before, edit, want string
		missing                  bool // no file before AppendLine
	}{
		{name: "newline at end", before: "alias ll='ls -l'\n", want: "alias ll='ls -l'\n"},
		{name: "no newline at end", before: "alias ll='ls -l'", want: "alias ll='ls -l'"},
		{name: "blank line at end", before: "a\n\n", want: "a\n\n"},
		{name: "created", missing: true},
		{name: "edited above", before: "a\n", edit: "b\n", want: "b\na\n"},
		{name: "edited below", before: "a\n", edit: "+tail\n", want: "a\ntail\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			rc := filepath.Join(dir, ".zshrc")
			if !tt.missing {
				if err := os.WriteFile(rc, []byte(tt.before), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			m := &Manifest{dir: filepath.Join(dir, "state")}
			if _, err := AppendLine(m, rc, unlineText); err != nil {
				t.Fatal(err)
			}
			switch {
			case len(tt.edit) > 0 && tt.edit[0] == '+':
				appendFile(t, rc, tt.edit[1:])
			case tt.edit != "":
				data, _ := os.ReadFile(rc)
				if err := os.WriteFile(rc, append([]byte(tt.edit), data...), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			u, err := planLineRemoval(m.Entries[0])
			if err != nil || !u.Found {
				t.Fatalf("planLineRemoval = %+v, %v", u, err)
			}
			if err := u.Do(m); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(rc)
			if tt.missing {
				if !errors.Is(err, fs.ErrNotExist) {
					t.Fatalf("file squadrn created is still there: %q, %v", got, err)
				}
			} else if string(got) != tt.want {
				t.Errorf("file = %q, want %q", got, tt.want)
			}
			if len(m.Entries) != 0 {
				t.Errorf("manifest still has %+v", m.Entries)
			}
		})
	}
}

// TestRemoveLine_ThroughLinkKeepsMode writes through a dotfile manager's link and keeps the
// file's mode.
func TestRemoveLine_ThroughLinkKeepsMode(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "dotfiles", "zshrc")
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		t.Fatal(err)
	}
	//nolint:gosec // G306: 0640 is the mode RemoveLine must keep
	if err := os.WriteFile(target, []byte("a\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	rc := filepath.Join(dir, ".zshrc")
	if err := os.Symlink(target, rc); err != nil {
		t.Fatal(err)
	}
	m := &Manifest{dir: filepath.Join(dir, "state")}
	if _, err := AppendLine(m, rc, unlineText); err != nil {
		t.Fatal(err)
	}
	u, err := planLineRemoval(m.Entries[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := u.Do(m); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Lstat(rc); err != nil || fi.Mode()&fs.ModeSymlink == 0 {
		t.Fatalf("the link was replaced: %v, %v", fi, err)
	}
	got, _ := os.ReadFile(target)
	fi, _ := os.Stat(target)
	if string(got) != "a\n" || fi.Mode().Perm() != 0o640 {
		t.Errorf("target = %q, mode %v", got, fi.Mode().Perm())
	}
}

// TestRemoveLine_TextGone leaves a file whose user took the lines out, and forgets it.
func TestRemoveLine_TextGone(t *testing.T) {
	dir := t.TempDir()
	rc := filepath.Join(dir, ".zshrc")
	if err := os.WriteFile(rc, []byte("a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := &Manifest{dir: filepath.Join(dir, "state")}
	if _, err := AppendLine(m, rc, unlineText); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(rc, []byte("rewritten\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	u, err := planLineRemoval(m.Entries[0])
	if err != nil || u.Found {
		t.Fatalf("planLineRemoval = %+v, %v", u, err)
	}
	if err := u.Do(m); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(rc); string(got) != "rewritten\n" || len(m.Entries) != 0 {
		t.Errorf("file = %q, entries %+v", got, m.Entries)
	}
	// A file deleted since is the same: nothing to do, nothing to remember.
	if err := os.Remove(rc); err != nil {
		t.Fatal(err)
	}
	if u, err := planLineRemoval(Entry{Path: rc, Line: unlineText}); err != nil || u.Found {
		t.Errorf("planLineRemoval of a missing file = %+v, %v", u, err)
	}
}

func appendFile(t *testing.T, path, text string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if _, err := f.WriteString(text); err != nil {
		t.Fatal(err)
	}
}

// Two lines appended to one file, as after init with another shim folder, each have an
// entry, and removing both, newest first, gives back the file as it was.
func TestPlanLineRemovals_TakesOutEveryLine(t *testing.T) {
	dir := t.TempDir()
	rc := filepath.Join(dir, ".zshrc")
	if err := os.WriteFile(rc, []byte("alias ll='ls -l'\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := &Manifest{dir: filepath.Join(dir, "state")}
	second := "# added by squadrn\nexport PATH=\"$HOME/other:$PATH\"\n"
	for _, text := range []string{unlineText, second} {
		if _, err := AppendLine(m, rc, text); err != nil {
			t.Fatal(err)
		}
	}
	if len(m.Entries) != 2 {
		t.Fatalf("entries = %+v, want one per line", m.Entries)
	}
	if err := m.Save(); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadManifest(m.dir)
	if err != nil || len(loaded.Entries) != 2 {
		t.Fatalf("LoadManifest() = %+v, %v", loaded, err)
	}

	us, err := PlanLineRemovals(loaded.Entries)
	if err != nil || len(us) != 2 || us[0].Entry.Line != second {
		t.Fatalf("planLineRemovals() = %+v, %v; want the newest line first", us, err)
	}
	for _, u := range us {
		if err := u.Do(loaded); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := os.ReadFile(rc); string(got) != "alias ll='ls -l'\n" {
		t.Fatalf(".zshrc = %q", got)
	}
	if len(loaded.Entries) != 0 {
		t.Fatalf("entries left: %+v", loaded.Entries)
	}
}
