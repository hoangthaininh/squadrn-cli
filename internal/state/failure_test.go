package state

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

// These tests put a regular file where a directory is expected, which fails the same way
// for root (the Fedora CI container) as for a normal user, unlike permission bits.

func aFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestApply_DeletingCreatedFileForgetsIt(t *testing.T) {
	f := newFixture(t)
	m, _ := LoadManifest(f.stateDir)
	if err := (Plan{{Action: ActionCreate, Path: f.fresh, Content: []byte("x")}}).Apply(m, ApplyOptions{Stamp: stamp}); err != nil {
		t.Fatal(err)
	}

	if err := (Plan{{Action: ActionDelete, Path: f.fresh}}).Apply(m, ApplyOptions{Stamp: stamp.Add(time.Second)}); err != nil {
		t.Fatal(err)
	}

	if len(m.Entries) != 0 {
		t.Fatalf("Entries = %+v, want none: the file is back to its state before squadrn", m.Entries)
	}
	if _, err := os.Stat(filepath.Join(f.stateDir, backupsDir)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("squadrn's own content was backed up")
	}
}

func TestApply_DeleteOfMissingFileRecordsNothing(t *testing.T) {
	f := newFixture(t)
	m, _ := LoadManifest(f.stateDir)

	if err := (Plan{{Action: ActionDelete, Path: f.fresh}}).Apply(m, ApplyOptions{Stamp: stamp}); err != nil {
		t.Fatal(err)
	}

	if len(m.Entries) != 0 {
		t.Fatalf("Entries = %+v, want none", m.Entries)
	}
}

func TestApply_FailsWhenStateDirIsAFile(t *testing.T) {
	m := &Manifest{dir: aFile(t)}
	target := filepath.Join(t.TempDir(), "x")

	err := (Plan{{Action: ActionCreate, Path: target, Content: []byte("x")}}).Apply(m, ApplyOptions{Stamp: stamp})

	if err == nil {
		t.Fatal("Apply succeeded without a usable state directory")
	}
	if _, err := os.Stat(target); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("a file was written before the journal")
	}
}

func TestApply_FailsWhenParentIsAFile(t *testing.T) {
	m, _ := LoadManifest(filepath.Join(t.TempDir(), "state"))

	err := (Plan{{Action: ActionCreate, Path: filepath.Join(aFile(t), "x")}}).Apply(m, ApplyOptions{Stamp: stamp})

	if err == nil {
		t.Fatal("Apply wrote under a regular file")
	}
}

func TestApply_FailsWhenTargetIsUnreadable(t *testing.T) {
	m, _ := LoadManifest(filepath.Join(t.TempDir(), "state"))

	err := (Plan{{Action: ActionModify, Path: t.TempDir(), Content: []byte("x")}}).Apply(m, ApplyOptions{Stamp: stamp})

	if err == nil {
		t.Fatal("Apply hashed a directory as a file")
	}
}

func TestLock_FailsWhenStateDirIsAFile(t *testing.T) {
	if _, err := Lock(aFile(t), 0); err == nil {
		t.Fatal("Lock succeeded without a usable state directory")
	}
	if _, err := Lock(filepath.Join(aFile(t), "state"), 0); err == nil {
		t.Fatal("Lock created a directory under a regular file")
	}
}

func TestLoadManifest_ReadErrorIsReturned(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, manifestFile), 0o700); err != nil {
		t.Fatal(err)
	}

	_, err := LoadManifest(dir)

	var me *msg.Error
	if err == nil || errors.As(err, &me) {
		t.Fatalf("LoadManifest() = %v, want the read error itself", err)
	}
}

func TestManifest_SaveFailsWhenDirIsAFile(t *testing.T) {
	if err := (&Manifest{dir: aFile(t)}).Save(); err == nil {
		t.Fatal("Save succeeded without a usable state directory")
	}
}

func TestLoadManifest_RejectsRelativePath(t *testing.T) {
	dir := t.TempDir()
	content := `{"schema_version": 1, "entries": [{"path": "rel", "action": "created"}]}`
	if err := os.WriteFile(filepath.Join(dir, manifestFile), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := LoadManifest(dir); err == nil {
		t.Fatal("LoadManifest accepted a relative path")
	}
}

func TestRecover_RejectsInvalidSteps(t *testing.T) {
	tests := map[string]string{
		"relative path":  `{"schema_version": 1, "steps": [{"action": "create", "path": "rel"}]}`,
		"unknown action": `{"schema_version": 1, "steps": [{"action": "move", "path": "/x"}]}`,
		"newer schema":   `{"schema_version": 2, "steps": []}`,
	}
	for name, content := range tests {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, journalFile), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			m, _ := LoadManifest(dir)

			_, err := Recover(dir, m)

			var me *msg.Error
			if !errors.As(err, &me) || me.Code != "state.invalid" {
				t.Fatalf("Recover() = %v, want state.invalid", err)
			}
		})
	}
}

func TestRecover_ReadErrorIsReturned(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, journalFile), 0o700); err != nil {
		t.Fatal(err)
	}
	m, _ := LoadManifest(dir)

	if _, err := Recover(dir, m); err == nil {
		t.Fatal("Recover ignored an unreadable journal")
	}
}

func TestSyncDir_MissingDirFails(t *testing.T) {
	if err := syncDir(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("syncDir succeeded on a missing directory")
	}
}

func TestApply_RejectsSamePathTwice(t *testing.T) {
	f := newFixture(t)
	m, _ := LoadManifest(f.stateDir)
	pl := Plan{
		{Action: ActionModify, Path: f.keep, Content: []byte("a")},
		{Action: ActionModify, Path: f.keep, Content: []byte("b")},
	}

	if err := pl.Apply(m, ApplyOptions{Stamp: stamp}); err == nil {
		t.Fatal("Apply accepted two changes to one path; the second would overwrite the first backup")
	}
	if content(t, f.keep) != "keep-old" {
		t.Fatal("a file was written before the plan was rejected")
	}
}

func TestApply_RefusesSymlinkTargets(t *testing.T) {
	f := newFixture(t)
	link := filepath.Join(f.home, "link.json")
	if err := os.Symlink(f.keep, link); err != nil {
		t.Fatal(err)
	}
	m, _ := LoadManifest(f.stateDir)

	err := (Plan{{Action: ActionModify, Path: link, Content: []byte("x")}}).Apply(m, ApplyOptions{Stamp: stamp})

	if err == nil {
		t.Fatal("Apply would replace a symlink with a regular file")
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatal("the symlink was replaced")
	}
}
