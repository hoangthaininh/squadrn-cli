package cli

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

func errorCode(err error) string {
	var me *msg.Error
	if errors.As(err, &me) {
		return me.Code
	}
	return ""
}

// TestRemoveClone takes the whole folder a clone made, and only what it put into a folder
// that was there before.
func TestRemoveClone(t *testing.T) {
	made := filepath.Join(t.TempDir(), "profile")
	writeFile(t, filepath.Join(made, ".git", "HEAD"), "ref: refs/heads/main\n")
	if err := removeClone(made, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(made); err == nil {
		t.Error("the folder the clone made is still there")
	}

	existed := filepath.Join(t.TempDir(), "profile")
	writeFile(t, filepath.Join(existed, ".git", "HEAD"), "ref: refs/heads/main\n")
	writeFile(t, filepath.Join(existed, "README.md"), "hi\n")
	if err := removeClone(existed, true); err != nil {
		t.Fatal(err)
	}
	if entries, err := os.ReadDir(existed); err != nil || len(entries) != 0 {
		t.Errorf("folder = %v, %v; want it there and empty", entries, err)
	}

	// A folder that cannot be listed is reported, not skipped.
	if err := removeClone(filepath.Join(t.TempDir(), "gone"), true); errorCode(err) != "state.io_failed" {
		t.Errorf("removeClone(missing) = %v, want state.io_failed", err)
	}
}

// TestRemoveClone_ReportsWhatItCannotDelete: a file in a folder without write permission
// stays, and the error says so.
func TestRemoveClone_ReportsWhatItCannotDelete(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root deletes regardless of permissions")
	}
	for _, existed := range []bool{true, false} {
		dir := filepath.Join(t.TempDir(), "profile")
		locked := filepath.Join(dir, "locked")
		writeFile(t, filepath.Join(locked, "f"), "x")
		if err := os.Chmod(locked, 0o500); err != nil { //nolint:gosec // a test folder made read-only
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(locked, 0o700) }) //nolint:gosec // restored for t.TempDir cleanup
		if err := removeClone(dir, existed); errorCode(err) != "state.io_failed" {
			t.Errorf("removeClone(existed=%v) = %v, want state.io_failed", existed, err)
		}
	}
}

// TestWriteTemplate_Fails: each step that can fail stops init with that step's error.
func TestWriteTemplate_Fails(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	file := filepath.Join(root, "file")
	writeFile(t, file, "x")
	if _, err := writeTemplate(ctx, filepath.Join(file, "profile"), filepath.Join(file, "profile", "squadrn.toml")); errorCode(err) != "state.io_failed" {
		t.Errorf("folder under a file: %v, want state.io_failed", err)
	}

	dir := filepath.Join(root, "taken")
	path := filepath.Join(dir, "squadrn.toml")
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := writeTemplate(ctx, dir, path); errorCode(err) != "state.io_failed" {
		t.Errorf("squadrn.toml is a folder: %v, want state.io_failed", err)
	}

	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	broken := filepath.Join(root, "broken")
	writeFile(t, filepath.Join(broken, ".git"), "not a gitdir\n")
	if _, err := writeTemplate(ctx, broken, filepath.Join(broken, "squadrn.toml")); errorCode(err) != "state.io_failed" {
		t.Errorf("git init in a broken repository: %v, want state.io_failed", err)
	}
}
