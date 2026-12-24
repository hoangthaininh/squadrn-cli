package state

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAppendLine(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "dotfiles", "zshrc")
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		t.Fatal(err)
	}
	//nolint:gosec // G306: 0640 is the mode AppendLine must keep
	if err := os.WriteFile(target, []byte("alias ll='ls -l'"), 0o640); err != nil {
		t.Fatal(err)
	}
	rc := filepath.Join(dir, ".zshrc")
	if err := os.Symlink(target, rc); err != nil {
		t.Fatal(err)
	}
	m := &Manifest{dir: filepath.Join(dir, "state")}
	text := "# added by squadrn\nexport PATH=\"$HOME/shims:$PATH\"\n"
	wrote, err := AppendLine(m, rc, text)
	if err != nil || !wrote {
		t.Fatalf("AppendLine = %v, %v", wrote, err)
	}
	got, _ := os.ReadFile(target)
	if string(got) != "alias ll='ls -l'\n\n"+text {
		t.Errorf("file = %q", got)
	}
	if fi, _ := os.Lstat(rc); fi.Mode()&os.ModeSymlink == 0 {
		t.Error("the link was replaced by a file")
	}
	if fi, _ := os.Stat(target); fi.Mode().Perm() != 0o640 {
		t.Errorf("mode %v, want 0640", fi.Mode().Perm())
	}
	if len(m.Entries) != 1 || m.Entries[0].Line != text || m.Entries[0].Action != EntryModified {
		t.Errorf("entries = %+v", m.Entries)
	}
	if wrote, err := AppendLine(m, rc, text); err != nil || wrote {
		t.Errorf("second AppendLine = %v, %v; want no write", wrote, err)
	}
	if err := m.Save(); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadManifest(m.dir); err != nil {
		t.Errorf("the manifest with a line does not load: %v", err)
	}
}

// The manifest knows the line before the file holds it, so a crash between the two never
// leaves a line uninstall does not find (INV-5).
func TestAppendLine_RecordsBeforeWriting(t *testing.T) {
	const text = "# added by squadrn\nexport PATH=\"$HOME/shims:$PATH\"\n"

	t.Run("no record, no line", func(t *testing.T) {
		dir := t.TempDir()
		rc, state := filepath.Join(dir, ".zshrc"), filepath.Join(dir, "state")
		for _, path := range []string{rc, state} { // a file where the state folder should be
			if err := os.WriteFile(path, []byte("x\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		m := &Manifest{dir: state}
		if wrote, err := AppendLine(m, rc, text); err == nil || wrote || len(m.Entries) != 0 {
			t.Errorf("AppendLine = %v, %v, entries %+v; want an error and no entry", wrote, err, m.Entries)
		}
		if got, _ := os.ReadFile(rc); string(got) != "x\n" {
			t.Errorf("the file changed without a record: %q", got)
		}
	})

	t.Run("a failed write keeps the record", func(t *testing.T) {
		dir := t.TempDir()
		m := &Manifest{dir: filepath.Join(dir, "state")}
		if _, err := AppendLine(m, filepath.Join(dir, "missing", ".zshrc"), text); err == nil {
			t.Fatal("AppendLine wrote into a folder that does not exist")
		}
		saved, err := LoadManifest(m.dir)
		if err != nil || len(m.Entries) != 1 || len(saved.Entries) != 1 {
			t.Fatalf("entries %+v, saved %+v, %v; want one", m.Entries, saved, err)
		}
		if u, err := planLineRemoval(saved.Entries[0]); err != nil || u.Found {
			t.Errorf("uninstall would take out a line that is not there: %+v, %v", u, err)
		}
	})

	t.Run("a crash before the write is finished by the next run", func(t *testing.T) {
		dir := t.TempDir()
		rc := filepath.Join(dir, ".zshrc")
		if err := os.WriteFile(rc, []byte("x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		m := &Manifest{dir: filepath.Join(dir, "state")}
		if _, err := AppendLine(m, rc, text); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(rc, []byte("x\n"), 0o600); err != nil { // as if it never landed
			t.Fatal(err)
		}
		m, err := LoadManifest(m.dir)
		if err != nil || len(m.Entries) != 1 {
			t.Fatalf("the line was not saved in the manifest: %+v, %v", m, err)
		}
		u, err := planLineRemoval(m.Entries[0])
		if err != nil || u.Found {
			t.Errorf("uninstall would take out a line that is not there: %+v, %v", u, err)
		}
		if wrote, err := AppendLine(m, rc, text); err != nil || !wrote || len(m.Entries) != 1 {
			t.Errorf("AppendLine = %v, %v, entries %+v", wrote, err, m.Entries)
		}
	})
}
