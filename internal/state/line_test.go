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
