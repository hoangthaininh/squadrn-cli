package state

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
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

// I/O failures are state.io_failed naming the action, the file and the system's reason,
// not an internal error that tells the user to file a bug.
func TestLoadManifest_ReadErrorIsIOFailed(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, manifestFile)
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}

	_, err := LoadManifest(dir)

	assertIOFailed(t, err, "could not read "+path+": is a directory")
}

// A failure while writing (here: the backup directory cannot be created) is state.io_failed.
func TestApply_UnwritablePathIsIOFailed(t *testing.T) {
	f := newFixture(t)
	m, _ := LoadManifest(f.stateDir)
	backups := filepath.Join(f.stateDir, backupsDir)
	pl := Plan{{Action: ActionModify, Path: f.keep, Content: []byte("keep-new")}}

	err := pl.apply(m, ApplyOptions{Stamp: stamp}, func(s string) error {
		if s == "journal" {
			return os.WriteFile(backups, []byte("x"), 0o600)
		}
		return nil
	})

	assertIOFailed(t, err, "could not create "+backups+": not a directory")
	if content(t, f.keep) != "keep-old" {
		t.Fatal("the file was written although its backup failed")
	}
}

func TestApply_ChangedFileIsFileChanged(t *testing.T) {
	f := newFixture(t)
	m, _ := LoadManifest(f.stateDir)

	err := f.plan().apply(m, ApplyOptions{Stamp: stamp}, func(s string) error {
		if s == "journal" {
			return os.WriteFile(f.keep, []byte("saved meanwhile"), 0o600)
		}
		return nil
	})

	var me *msg.Error
	if !errors.As(err, &me) || me.Code != "state.file_changed" || me.Args["path"] != f.keep {
		t.Fatalf("apply() = %v, want state.file_changed for %s", err, f.keep)
	}
}

func TestIOError_KeepsCodedErrorsAndNil(t *testing.T) {
	coded := msg.New("state.locked", nil)
	if got := IOError("write", "/x", coded); !errors.Is(got, coded) || IOError("write", "/x", nil) != nil {
		t.Fatal("IOError changed an error that already has a code, or wrapped nil")
	}
	err := IOError("write", "/x", errors.New("odd failure"))
	assertIOFailed(t, err, "could not write /x: odd failure")
}

func assertIOFailed(t *testing.T, err error, want string) {
	t.Helper()
	var me *msg.Error
	if !errors.As(err, &me) || me.Code != "state.io_failed" {
		t.Fatalf("error = %v, want state.io_failed", err)
	}
	if want != "" && me.Error() != want {
		t.Fatalf("message = %q, want %q", me.Error(), want)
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
		"unclean path":   `{"schema_version": 1, "steps": [{"action": "create", "path": "/x/../y"}]}`,
		"bad hash":       `{"schema_version": 1, "steps": [{"action": "create", "path": "/x", "after": "sha256:zz"}]}`,
		"backup outside": `{"schema_version": 1, "steps": [{"action": "modify", "path": "/x", "backup": "/etc/x"}]}`,
		"trailing data":  `{"schema_version": 1, "steps": []}]`,
		// A damaged or edited journal must not write content other than the hash it records,
		// nor strip a file's mode.
		"content differs from its hash": `{"schema_version": 1, "steps": [{"action": "create", "path": "/x", "content": "eA==", "mode": 384, "after": "` + hashOf(nil) + `"}]}`,
		"no mode":                       `{"schema_version": 1, "steps": [{"action": "create", "path": "/x", "after": "` + hashOf(nil) + `"}]}`,
		"mode with a type bit":          `{"schema_version": 1, "steps": [{"action": "create", "path": "/x", "mode": 2147484032, "after": "` + hashOf(nil) + `"}]}`,
		"delete with content":           `{"schema_version": 1, "steps": [{"action": "delete", "path": "/x", "content": "eA=="}]}`,
		"backup without a before":       `{"schema_version": 1, "steps": [{"action": "modify", "path": "/x", "mode": 384, "after": "` + hashOf(nil) + `", "backup": "STATE/backups/x"}]}`,
	}
	for name, content := range tests {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			content = strings.ReplaceAll(content, "STATE", dir)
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

	_, err := Recover(dir, m)

	assertIOFailed(t, err, "could not read "+filepath.Join(dir, journalFile)+": is a directory")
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

	var me *msg.Error
	if !errors.As(err, &me) || me.Code != "state.symlink" || me.Args["path"] != link {
		t.Fatalf("Apply() = %v, want state.symlink naming the link", err)
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatal("the symlink was replaced")
	}
}

// An ordinary write failure halfway through Apply must not leave a journal that blocks every
// later command: what was written is recorded, the rest is left undone, the journal is gone.
func TestApply_WriteFailureRecordsProgressAndRemovesJournal(t *testing.T) {
	f := newFixture(t)
	m, _ := LoadManifest(f.stateDir)
	blockedDir := filepath.Join(f.home, "blocked")
	pl := Plan{
		{Action: ActionModify, Path: f.keep, Content: []byte("keep-new"), Mode: 0o600},
		{Action: ActionCreate, Path: filepath.Join(blockedDir, "x.md"), Content: []byte("x")},
		{Action: ActionCreate, Path: f.fresh, Content: []byte("fresh-new")},
	}
	// After the first write, a regular file takes the place of the second one's directory.
	err := pl.apply(m, ApplyOptions{Stamp: stamp}, func(s string) error {
		if s == "write:"+f.keep {
			return os.WriteFile(blockedDir, []byte("x"), 0o600)
		}
		return nil
	})
	if err == nil {
		t.Fatal("Apply succeeded with an unwritable path")
	}

	if _, err := os.Stat(filepath.Join(f.stateDir, journalFile)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("journal left behind after an ordinary failure")
	}
	reloaded, _ := LoadManifest(f.stateDir)
	if e := reloaded.entry(f.keep); e.After != hashOf([]byte("keep-new")) || content(t, e.Backup) != "keep-old" {
		t.Fatalf("written file not recorded: %+v", e)
	}
	if content(t, f.fresh) != "" || reloaded.entry(f.fresh).Path != "" {
		t.Fatal("Apply went on after the failure")
	}
	if err := (Plan{{Action: ActionCreate, Path: f.fresh, Content: []byte("y")}}).Apply(reloaded, ApplyOptions{Stamp: stamp.Add(time.Second)}); err != nil {
		t.Fatalf("next Apply blocked: %v", err)
	}
}

// A file the user saved after the plan was made is neither backed up wrongly nor overwritten.
func TestApply_StopsWhenAFileChangedSinceThePlan(t *testing.T) {
	f := newFixture(t)
	m, _ := LoadManifest(f.stateDir)
	err := f.plan().apply(m, ApplyOptions{Stamp: stamp}, func(s string) error {
		if s == "journal" {
			return os.WriteFile(f.keep, []byte("saved meanwhile"), 0o600)
		}
		return nil
	})

	if err == nil || !strings.Contains(err.Error(), "changed while squadrn was applying the plan") {
		t.Fatalf("apply() = %v, want a changed-file error", err)
	}
	if content(t, f.keep) != "saved meanwhile" {
		t.Fatal("the user's save was overwritten")
	}
	if _, err := os.Stat(filepath.Join(f.stateDir, journalFile)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("journal left behind")
	}
}

// A step that cannot be finished is reported, the others are finished, and the journal is
// removed, so the next command is not blocked forever.
func TestRecover_StepErrorDoesNotBlockLaterRuns(t *testing.T) {
	f := newFixture(t)
	m, _ := LoadManifest(f.stateDir)
	crash := errors.New("crash")
	_ = f.plan().apply(m, ApplyOptions{Stamp: stamp}, func(s string) error {
		if s == "journal" {
			return crash
		}
		return nil
	})
	// The directory of fresh.md becomes a regular file, so its write fails.
	if err := os.WriteFile(filepath.Join(f.home, "new"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	report, err := Recover(f.stateDir, m)

	if err == nil || !strings.Contains(err.Error(), f.fresh) {
		t.Fatalf("Recover() error = %v, want one naming %s", err, f.fresh)
	}
	if report.Finished != 2 || content(t, f.keep) != "keep-new" || content(t, f.gone) != "" {
		t.Fatalf("other steps not finished: %+v", report)
	}
	if _, err := os.Stat(filepath.Join(f.stateDir, journalFile)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("journal left behind")
	}
	if _, err := Recover(f.stateDir, m); err != nil {
		t.Fatalf("second Recover: %v", err)
	}
}

// A user edit after the backup was made keeps the backup in the manifest for uninstall.
func TestRecover_ConflictAfterBackupKeepsTheBackup(t *testing.T) {
	f := newFixture(t)
	m, _ := LoadManifest(f.stateDir)
	crash := errors.New("crash")
	_ = f.plan().apply(m, ApplyOptions{Stamp: stamp}, func(s string) error {
		if s == "backup:"+f.keep {
			return crash
		}
		return nil
	})
	if err := os.WriteFile(f.keep, []byte("user edit"), 0o600); err != nil {
		t.Fatal(err)
	}

	report, err := Recover(f.stateDir, m)
	if err != nil {
		t.Fatal(err)
	}

	e := m.entry(f.keep)
	if len(report.Conflicts) != 1 || e.Action != EntryModified || content(t, e.Backup) != "keep-old" || e.Before != hashOf([]byte("keep-old")) {
		t.Fatalf("report = %+v, entry = %+v", report, e)
	}
	if content(t, f.keep) != "user edit" {
		t.Fatal("Recover overwrote the user's edit")
	}
}

func TestRecover_AppliesModeOnlyChange(t *testing.T) {
	f := newFixture(t)
	m, _ := LoadManifest(f.stateDir)
	crash := errors.New("crash")
	_ = (Plan{{Action: ActionModify, Path: f.keep, Content: []byte("keep-old"), Mode: 0o640}}).apply(m, ApplyOptions{Stamp: stamp}, func(s string) error {
		if s == "journal" {
			return crash
		}
		return nil
	})

	if _, err := Recover(f.stateDir, m); err != nil {
		t.Fatal(err)
	}

	if mode := stat(t, f.keep).Mode().Perm(); mode != 0o640 {
		t.Fatalf("mode = %v, want 0640", mode)
	}
}

func TestRecover_RemovesLeftoverTempFiles(t *testing.T) {
	f := newFixture(t)
	m, _ := LoadManifest(f.stateDir)
	_ = f.plan().apply(m, ApplyOptions{Stamp: stamp}, func(s string) error {
		if s == "journal" {
			return errors.New("crash")
		}
		return nil
	})
	leftover := filepath.Join(f.home, tempPrefix+"123")
	if err := os.WriteFile(leftover, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := Recover(f.stateDir, m); err != nil {
		t.Fatal(err)
	}

	assertNoTempFiles(t, f.home)
}

func TestRecover_TreatsNonRegularPathAsConflict(t *testing.T) {
	f := newFixture(t)
	m, _ := LoadManifest(f.stateDir)
	_ = f.plan().apply(m, ApplyOptions{Stamp: stamp}, func(s string) error {
		if s == "journal" {
			return errors.New("crash")
		}
		return nil
	})
	if err := os.Remove(f.keep); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(f.keep, 0o700); err != nil {
		t.Fatal(err)
	}

	report, err := Recover(f.stateDir, m)

	if err != nil || len(report.Conflicts) != 1 || report.Conflicts[0] != f.keep {
		t.Fatalf("Recover() = %+v, %v", report, err)
	}
}

func TestLock_ReleaseTwiceIsHarmless(t *testing.T) {
	dir := t.TempDir()
	releaseA, err := Lock(dir, 0)
	if err != nil {
		t.Fatal(err)
	}
	releaseA()
	releaseB, err := Lock(dir, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer releaseB()

	releaseA() // must not unlock B, which may reuse A's descriptor

	if _, err := Lock(dir, 0); err == nil {
		t.Fatal("a third Lock succeeded while B holds the lock")
	}
}

func TestLock_MakesExistingStateDirPrivate(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	if err := os.Mkdir(dir, 0o755); err != nil { //nolint:gosec // the test needs a group-readable directory to check it is made private
		t.Fatal(err)
	}

	release, err := Lock(dir, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer release()

	if mode := stat(t, dir).Mode().Perm(); mode != 0o700 {
		t.Fatalf("state dir mode = %v, want 0700", mode)
	}
}

// A crash before the backup of a mode-only change still leaves the backup the manifest names.
func TestRecover_ModeOnlyChangeTakesItsBackup(t *testing.T) {
	f := newFixture(t)
	m, _ := LoadManifest(f.stateDir)
	_ = (Plan{{Action: ActionModify, Path: f.keep, Content: []byte("keep-old"), Mode: 0o640}}).apply(m, ApplyOptions{Stamp: stamp}, func(s string) error {
		if s == "journal" {
			return errors.New("crash")
		}
		return nil
	})

	if _, err := Recover(f.stateDir, m); err != nil {
		t.Fatal(err)
	}

	if e := m.entry(f.keep); e.Backup == "" || content(t, e.Backup) != "keep-old" {
		t.Fatalf("entry = %+v, want a backup on disk", e)
	}
}

// A file that already holds the planned content when Apply finds it changed is not recorded
// with a backup that was never taken.
func TestApply_ChangedFileIsNotRecordedWithoutItsBackup(t *testing.T) {
	f := newFixture(t)
	m, _ := LoadManifest(f.stateDir)
	err := f.plan().apply(m, ApplyOptions{Stamp: stamp}, func(s string) error {
		if s == "journal" {
			return os.WriteFile(f.keep, []byte("keep-new"), 0o600)
		}
		return nil
	})

	if err == nil {
		t.Fatal("apply() succeeded although the file changed")
	}
	if e := m.entry(f.keep); e.Path != "" {
		t.Fatalf("entry = %+v, want none", e)
	}
}

func TestRemoveTemps_TakesTheDirectoryLiterally(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "[wip]")
	other := filepath.Join(root, "w")
	for _, d := range []string{dir, other} {
		if err := os.Mkdir(d, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, tempPrefix+"1"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	removeTemps(dir)

	assertNoTempFiles(t, dir)
	if content(t, filepath.Join(other, tempPrefix+"1")) != "" || stat(t, filepath.Join(other, tempPrefix+"1")) == nil {
		t.Fatal("removeTemps touched another directory")
	}
}

// A failed write of a mode-only change is recorded when the mode landed, since content
// hashes cannot tell, so uninstall can restore the original mode.
func TestStep_LandedSeesAModeOnlyChange(t *testing.T) {
	path := aFile(t)
	if err := os.Chmod(path, 0o400); err != nil {
		t.Fatal(err)
	}
	h := hashOf([]byte("x"))

	if !(step{Path: path, Before: h, After: h, Mode: 0o400}).landed() {
		t.Error("a mode-only change at its target mode did not count as landed")
	}
	if (step{Path: path, Before: h, After: h, Mode: 0o600}).landed() {
		t.Error("a mode-only change at another mode counted as landed")
	}
	if !(step{Path: path, Before: hashOf(nil), After: h, Mode: 0o600}).landed() {
		t.Error("a content change at its target hash did not count as landed")
	}
}

// The backup holds exactly the content the plan was made from: a save just before it is
// file_changed, not a backup of the user's new content under the old hash.
func TestStep_BackupRefusesAFileChangedMeanwhile(t *testing.T) {
	path := aFile(t)
	s := step{Path: path, Before: hashOf([]byte("old")), Backup: filepath.Join(t.TempDir(), "b")}

	err := s.backup(true)

	var me *msg.Error
	if !errors.As(err, &me) || me.Code != "state.file_changed" {
		t.Fatalf("backup() = %v, want state.file_changed", err)
	}
	if _, err := os.Lstat(s.Backup); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("a backup was written")
	}
}

// A crash while the journal was written leaves its temp file, with the whole planned
// content, in the state directory; the next Recover removes it even with no journal.
func TestRecover_RemovesTempFilesInTheStateDir(t *testing.T) {
	dir := t.TempDir()
	leftover := filepath.Join(dir, tempPrefix+"journal")
	if err := os.WriteFile(leftover, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	m, _ := LoadManifest(dir)

	if _, err := Recover(dir, m); err != nil {
		t.Fatal(err)
	}

	assertNoTempFiles(t, dir)
}
