package cli

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func wantFileChanged(t *testing.T, err error, path string) {
	t.Helper()
	var me *msg.Error
	if !errors.As(err, &me) || me.Code != "state.file_changed" || me.Args["path"] != path {
		t.Fatalf("writeSettings() = %v, want state.file_changed for %s", err, path)
	}
}

// TestWriteSettings_KeepsAFileSavedSinceThePlan: ide vscode install plans its edit, waits for
// the confirmation, and the editor saves the file meanwhile; the save stays.
func TestWriteSettings_KeepsAFileSavedSinceThePlan(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	writeFile(t, path, "{\n  \"editor.fontSize\": 14\n}\n")
	data, _, _, ok, err := readEditorSettings(path)
	if err != nil || !ok {
		t.Fatalf("readEditorSettings() = %v, %v", ok, err)
	}
	out, err := jsoncSet(data, vscodeWrapperKey, `"/shims/claude-ide"`)
	if err != nil {
		t.Fatal(err)
	}
	saved := "{\n  \"editor.fontSize\": 16\n}\n"
	writeFile(t, path, saved)

	wantFileChanged(t, writeSettings(path, data, out), path)
	if got, _ := os.ReadFile(path); string(got) != saved {
		t.Fatalf("settings = %q, want the editor's save %q", got, saved)
	}

	// A file deleted since is not written back either.
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	wantFileChanged(t, writeSettings(path, saved, out), path)
	if _, err := os.Lstat(path); err == nil {
		t.Fatal("a deleted settings file was written back")
	}
}

// TestWriteSettings_WritesThroughALinkKeepingTheMode: the plan still holds, so the target of
// the link is written and keeps its mode.
func TestWriteSettings_WritesThroughALinkKeepingTheMode(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "dotfiles", "settings.json")
	writeFile(t, target, "{}\n")
	if err := os.Chmod(target, 0o640); err != nil { //nolint:gosec // a mode other than the default, to see it kept
		t.Fatal(err)
	}
	link := filepath.Join(dir, "User", "settings.json")
	if err := os.MkdirAll(filepath.Dir(link), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}

	if err := writeSettings(link, "{}\n", "{\"a\": 1}\n"); err != nil {
		t.Fatal(err)
	}

	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("the link was replaced: %v, %v", fi, err)
	}
	fi, err := os.Stat(target)
	if err != nil || fi.Mode().Perm() != 0o640 {
		t.Fatalf("target mode = %v, %v; want 0640", fi, err)
	}
	if got, _ := os.ReadFile(target); string(got) != "{\"a\": 1}\n" {
		t.Fatalf("target = %q", got)
	}
}

// TestUninstallEditor_KeepsAFileSavedSinceThePlan: self uninstall plans taking the setting
// out, and the editor saves the file before the write; the save stays.
func TestUninstallEditor_KeepsAFileSavedSinceThePlan(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	value := `"/shims/claude-ide"`
	writeFile(t, path, "{\n  \""+vscodeWrapperKey+"\": "+value+"\n}\n")
	var u uninstallPlan
	if err := u.editor(state.Entry{Path: path, JSONKey: vscodeWrapperKey, After: state.ValueHash([]byte(value))}); err != nil {
		t.Fatal(err)
	}
	if len(u.editors) != 1 {
		t.Fatalf("editors = %+v, want the setting planned out", u.editors)
	}
	saved := "{\n  \"" + vscodeWrapperKey + "\": " + value + ",\n  \"editor.fontSize\": 16\n}\n"
	writeFile(t, path, saved)

	e := u.editors[0]
	wantFileChanged(t, writeSettings(e.path, e.before, e.data), path)
	if got, _ := os.ReadFile(path); string(got) != saved {
		t.Fatalf("settings = %q, want the editor's save", got)
	}
}

// TestSetWrapper_RecordsBeforeWriting: a crash between the manifest and the settings file
// leaves a record of a value that is not there, never a value uninstall does not know (INV-5).
func TestSetWrapper_RecordsBeforeWriting(t *testing.T) {
	const value = `"/shims/claude-ide"`
	plan := func(t *testing.T, path string) editorEdit {
		t.Helper()
		data, _, _, _, err := readEditorSettings(path)
		if err != nil {
			t.Fatal(err)
		}
		out, err := jsoncSet(data, vscodeWrapperKey, value)
		if err != nil {
			t.Fatal(err)
		}
		return editorEdit{path, data, out}
	}
	load := func(t *testing.T, dir string) *state.Manifest {
		t.Helper()
		m, err := state.LoadManifest(dir)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}

	t.Run("no record, no value", func(t *testing.T) {
		dir := t.TempDir()
		path, stateDir := filepath.Join(dir, "settings.json"), filepath.Join(dir, "state")
		writeFile(t, path, "{}\n")
		m := load(t, stateDir)
		writeFile(t, stateDir, "") // a file where the state folder should be: the save fails
		if err := setWrapper(m, plan(t, path), value); err == nil {
			t.Fatal("setWrapper succeeded without a manifest")
		}
		if got, _ := os.ReadFile(path); string(got) != "{}\n" {
			t.Errorf("the settings changed without a record: %s", got)
		}
	})

	t.Run("a write that fails keeps the record", func(t *testing.T) {
		dir := t.TempDir()
		path, stateDir := filepath.Join(dir, "settings.json"), filepath.Join(dir, "state")
		writeFile(t, path, "{}\n")
		e := plan(t, path)
		writeFile(t, path, "{ }\n") // the editor saves meanwhile
		wantFileChanged(t, setWrapper(load(t, stateDir), e, value), path)
		entry, ok := load(t, stateDir).RecordedKey(path, vscodeWrapperKey)
		if !ok || entry.After != state.ValueHash([]byte(value)) {
			t.Errorf("record = %+v, %v", entry, ok)
		}
	})

	t.Run("a value replaced is recorded once it is there", func(t *testing.T) {
		dir := t.TempDir()
		path, stateDir := filepath.Join(dir, "settings.json"), filepath.Join(dir, "state")
		old := `"/old/claude-ide"`
		writeFile(t, path, `{"`+vscodeWrapperKey+`": `+old+"}\n")
		m := load(t, stateDir)
		m.RecordKey(path, vscodeWrapperKey, []byte(old))
		if err := m.Save(); err != nil {
			t.Fatal(err)
		}
		e := plan(t, path)
		writeFile(t, path, `{"`+vscodeWrapperKey+`": `+old+" }\n")
		wantFileChanged(t, setWrapper(m, e, value), path)
		// The file still holds the old value, so the record must still know it.
		entry, _ := load(t, stateDir).RecordedKey(path, vscodeWrapperKey)
		if entry.After != state.ValueHash([]byte(old)) {
			t.Error("the record lost the value the file still holds")
		}
	})
}
