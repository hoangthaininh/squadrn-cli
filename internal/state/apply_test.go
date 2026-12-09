package state

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

var stamp = time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)

type fixture struct {
	stateDir string
	home     string
	keep     string // exists before, modified by the plan
	gone     string // exists before, deleted by the plan
	fresh    string // created by the plan, in a directory that does not exist yet
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	root := t.TempDir()
	f := fixture{
		stateDir: filepath.Join(root, "state"),
		home:     filepath.Join(root, "home"),
	}
	f.keep = filepath.Join(f.home, "keep.json")
	f.gone = filepath.Join(f.home, "gone.json")
	f.fresh = filepath.Join(f.home, "new", "dir", "fresh.md")
	if err := os.MkdirAll(f.home, 0o700); err != nil {
		t.Fatal(err)
	}
	for path, content := range map[string]string{f.keep: "keep-old", f.gone: "gone-old"} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func (f fixture) plan() Plan {
	return Plan{
		{Action: ActionModify, Path: f.keep, Content: []byte("keep-new"), Mode: 0o600},
		{Action: ActionDelete, Path: f.gone},
		{Action: ActionCreate, Path: f.fresh, Content: []byte("fresh-new"), Mode: 0o644},
	}
}

// old and new content of every path the plan touches; "" means the file is absent.
func (f fixture) states() map[string][2]string {
	return map[string][2]string{
		f.keep:  {"keep-old", "keep-new"},
		f.gone:  {"gone-old", ""},
		f.fresh: {"", "fresh-new"},
	}
}

func content(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestApply_WritesFilesBackupsAndManifest(t *testing.T) {
	f := newFixture(t)
	m, err := LoadManifest(f.stateDir)
	if err != nil {
		t.Fatal(err)
	}

	if err := f.plan().Apply(m, ApplyOptions{Stamp: stamp}); err != nil {
		t.Fatal(err)
	}

	for path, s := range f.states() {
		if got := content(t, path); got != s[1] {
			t.Errorf("%s = %q, want %q", path, got, s[1])
		}
	}
	if mode := stat(t, f.fresh).Mode().Perm(); mode != 0o644 {
		t.Errorf("created file mode = %v, want 0644", mode)
	}
	if _, err := os.Stat(filepath.Join(f.stateDir, journalFile)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("journal still present after a complete Apply (%v)", err)
	}

	loaded, err := LoadManifest(f.stateDir)
	if err != nil {
		t.Fatal(err)
	}
	byPath := map[string]Entry{}
	for _, e := range loaded.Entries {
		byPath[e.Path] = e
	}
	keep := byPath[f.keep]
	if keep.Action != EntryModified || keep.Before != hashOf([]byte("keep-old")) || keep.After != hashOf([]byte("keep-new")) {
		t.Errorf("keep entry = %+v", keep)
	}
	if got := content(t, keep.Backup); got != "keep-old" {
		t.Errorf("backup of keep = %q, want keep-old", got)
	}
	if !strings.Contains(keep.Backup, filepath.Join(backupsDir, "2026-12-04T10-00-00.000Z")) {
		t.Errorf("backup path %q does not use the stamp", keep.Backup)
	}
	gone := byPath[f.gone]
	if gone.Action != EntryModified || gone.After != "" || content(t, gone.Backup) != "gone-old" {
		t.Errorf("gone entry = %+v", gone)
	}
	if fresh := byPath[f.fresh]; fresh.Action != EntryCreated || fresh.Before != "" || fresh.Backup != "" {
		t.Errorf("fresh entry = %+v", fresh)
	}
}

func TestApply_DryRunWritesNothing(t *testing.T) {
	f := newFixture(t)
	m, _ := LoadManifest(f.stateDir)

	if err := f.plan().Apply(m, ApplyOptions{DryRun: true, Stamp: stamp}); err != nil {
		t.Fatal(err)
	}

	for path, s := range f.states() {
		if got := content(t, path); got != s[0] {
			t.Errorf("%s = %q after a dry run, want %q", path, got, s[0])
		}
	}
	if _, err := os.Stat(f.stateDir); !errors.Is(err, os.ErrNotExist) {
		t.Error("a dry run created the state directory")
	}
}

func TestApply_RejectsChangesOutsideItsScope(t *testing.T) {
	dir := t.TempDir()
	m, _ := LoadManifest(filepath.Join(dir, "state"))
	tests := map[string]Change{
		"relative path": {Action: ActionCreate, Path: "rel"},
		// Recover accepts only clean paths, so these would leave a journal no run can finish.
		"unclean path": {Action: ActionCreate, Path: filepath.Join(dir, "a") + "/../b"},
		"double slash": {Action: ActionCreate, Path: dir + "//x"},
		"json key":     {Action: ActionModify, Path: filepath.Join(dir, "s.json"), JSONKey: "permissions.deny"},
		"unknown":      {Action: "move", Path: filepath.Join(dir, "x")},
	}
	for name, c := range tests {
		t.Run(name, func(t *testing.T) {
			if err := (Plan{c}).Apply(m, ApplyOptions{Stamp: stamp}); err == nil {
				t.Fatal("Apply accepted an unsupported change")
			}
		})
	}
	if err := (Plan{{Action: ActionCreate, Path: filepath.Join(dir, "x")}}).Apply(m, ApplyOptions{}); err == nil {
		t.Fatal("Apply accepted a zero stamp")
	}
}

func TestApply_SecondRunKeepsOriginalState(t *testing.T) {
	f := newFixture(t)
	m, _ := LoadManifest(f.stateDir)
	if err := f.plan().Apply(m, ApplyOptions{Stamp: stamp}); err != nil {
		t.Fatal(err)
	}
	first := m.entry(f.keep)

	again := Plan{{Action: ActionModify, Path: f.keep, Content: []byte("keep-newer"), Mode: 0o600}}
	if err := again.Apply(m, ApplyOptions{Stamp: stamp.Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}

	e := m.entry(f.keep)
	if e.Action != EntryModified || e.Before != first.Before || e.Backup != first.Backup {
		t.Fatalf("entry after second run = %+v, want the original before-state %+v kept", e, first)
	}
	if e.After != hashOf([]byte("keep-newer")) {
		t.Fatalf("After = %q, want the newest hash", e.After)
	}
	if content(t, first.Backup) != "keep-old" {
		t.Fatal("the original backup was overwritten")
	}
}

func TestApply_RefusesWhileJournalPending(t *testing.T) {
	f := newFixture(t)
	m, _ := LoadManifest(f.stateDir)
	crash := errors.New("crash")
	_ = f.plan().apply(m, ApplyOptions{Stamp: stamp}, func(string) error { return crash })

	err := f.plan().Apply(m, ApplyOptions{Stamp: stamp})

	if err == nil {
		t.Fatal("Apply ran over a pending journal; Recover must run first")
	}
}

// INV-7: stopping at any step leaves every file entirely old or entirely new, and the next
// Recover finishes the plan and the manifest.
func TestApply_INV7_CrashAtEachStep(t *testing.T) {
	var steps []string
	{
		f := newFixture(t)
		m, _ := LoadManifest(f.stateDir)
		if err := f.plan().apply(m, ApplyOptions{Stamp: stamp}, func(s string) error {
			steps = append(steps, s)
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	if len(steps) < 5 {
		t.Fatalf("only %d crash points: %v", len(steps), steps)
	}

	for i, step := range steps {
		t.Run(fmt.Sprintf("%02d_%s", i, filepath.Base(step)), func(t *testing.T) {
			f := newFixture(t)
			m, _ := LoadManifest(f.stateDir)
			n := 0
			crash := errors.New("crash")
			err := f.plan().apply(m, ApplyOptions{Stamp: stamp}, func(string) error {
				if n == i {
					return crash
				}
				n++
				return nil
			})
			if !errors.Is(err, crash) {
				t.Fatalf("apply() = %v, want the injected crash", err)
			}
			for path, s := range f.states() {
				if got := content(t, path); got != s[0] && got != s[1] {
					t.Fatalf("%s = %q after crash, want %q or %q", path, got, s[0], s[1])
				}
			}

			fresh, err := LoadManifest(f.stateDir)
			if err != nil {
				t.Fatal(err)
			}
			report, err := Recover(f.stateDir, fresh)
			if err != nil {
				t.Fatal(err)
			}

			if len(report.Conflicts) != 0 {
				t.Fatalf("conflicts = %v, want none", report.Conflicts)
			}
			for path, s := range f.states() {
				if got := content(t, path); got != s[1] {
					t.Errorf("%s = %q after Recover, want %q", path, got, s[1])
				}
			}
			reloaded, _ := LoadManifest(f.stateDir)
			if e := reloaded.entry(f.keep); e.After != hashOf([]byte("keep-new")) || content(t, e.Backup) != "keep-old" {
				t.Errorf("keep entry after Recover = %+v", e)
			}
			if _, err := os.Stat(filepath.Join(f.stateDir, journalFile)); !errors.Is(err, os.ErrNotExist) {
				t.Error("journal still present after Recover")
			}
		})
	}
}

// INV-7: a file the user changed between the crash and the next run is left alone and reported.
func TestRecover_INV7_KeepsUserEditAndReportsIt(t *testing.T) {
	f := newFixture(t)
	m, _ := LoadManifest(f.stateDir)
	crash := errors.New("crash")
	_ = f.plan().apply(m, ApplyOptions{Stamp: stamp}, func(s string) error {
		if s == "journal" {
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

	if len(report.Conflicts) != 1 || report.Conflicts[0] != f.keep {
		t.Fatalf("Conflicts = %v, want [%s]", report.Conflicts, f.keep)
	}
	if report.Finished != 2 {
		t.Fatalf("Finished = %d, want 2", report.Finished)
	}
	if content(t, f.keep) != "user edit" {
		t.Fatal("Recover overwrote the user's edit")
	}
}

func TestRecover_NoJournalIsNoop(t *testing.T) {
	dir := t.TempDir()
	m, _ := LoadManifest(dir)
	report, err := Recover(dir, m)
	if err != nil || report.Finished != 0 || len(report.Conflicts) != 0 {
		t.Fatalf("Recover() = %+v, %v", report, err)
	}
}

func TestRecover_UnreadableJournalIsStateInvalid(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, journalFile), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	m, _ := LoadManifest(dir)

	_, err := Recover(dir, m)

	var me *msg.Error
	if !errors.As(err, &me) || me.Code != "state.invalid" {
		t.Fatalf("Recover() error = %v, want state.invalid", err)
	}
}

func TestPending_CountsWithoutRecovering(t *testing.T) {
	f := newFixture(t)
	if n, err := Pending(f.stateDir); n != 0 || err != nil {
		t.Fatalf("Pending without a journal = %d, %v", n, err)
	}
	m, _ := LoadManifest(f.stateDir)
	crash := errors.New("crash")
	_ = f.plan().apply(m, ApplyOptions{Stamp: stamp}, func(string) error { return crash })
	n, err := Pending(f.stateDir)
	if err != nil || n != len(f.plan()) {
		t.Errorf("Pending = %d, %v; want %d", n, err, len(f.plan()))
	}
	if _, err := os.Stat(filepath.Join(f.stateDir, journalFile)); err != nil {
		t.Error("Pending removed the journal")
	}
	if err := os.WriteFile(filepath.Join(f.stateDir, journalFile), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Pending(f.stateDir); err == nil {
		t.Error("a broken journal gave no error")
	}
}
