package state

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWriteAtomic_WritesContentAndExactMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}

	// 0666 would become 0644 under the usual umask if the mode were left to open(2).
	if err := WriteAtomic(path, []byte("new"), 0o666); err != nil {
		t.Fatal(err)
	}

	if got := readString(t, path); got != "new" {
		t.Fatalf("content = %q, want new", got)
	}
	if mode := stat(t, path).Mode().Perm(); mode != 0o666 {
		t.Fatalf("mode = %v, want 0666", mode)
	}
	assertNoTempFiles(t, filepath.Dir(path))
}

func TestWriteAtomic_FailureLeavesTargetAndNoTempFile(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "keep"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if err := WriteAtomic(target, []byte("x"), 0o600); err == nil {
		t.Fatal("WriteAtomic over a non-empty directory succeeded")
	}
	if !stat(t, target).IsDir() || content(t, filepath.Join(target, "keep")) != "" {
		t.Fatal("target directory was replaced")
	}
	assertNoTempFiles(t, dir)
}

func TestWriteAtomic_MissingDirectoryFails(t *testing.T) {
	if err := WriteAtomic(filepath.Join(t.TempDir(), "no", "file"), nil, 0o600); err == nil {
		t.Fatal("WriteAtomic into a missing directory succeeded")
	}
}

func TestWriteAtomic_ReplacesSymlinkItself(t *testing.T) {
	dir := t.TempDir()
	realPath := filepath.Join(dir, "real")
	link := filepath.Join(dir, "link")
	if err := os.WriteFile(realPath, []byte("real"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realPath, link); err != nil {
		t.Fatal(err)
	}

	if err := WriteAtomic(link, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}

	if readString(t, realPath) != "real" {
		t.Fatal("the symlink target was written; WriteAtomic must replace the path itself")
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink != 0 {
		t.Fatalf("link is still a symlink (%v)", err)
	}
}

func readString(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func stat(t *testing.T, path string) os.FileInfo {
	t.Helper()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return fi
}

func assertNoTempFiles(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), tempPrefix) {
			t.Fatalf("temporary file left behind: %s", filepath.Join(dir, e.Name()))
		}
	}
}

// A target name near NAME_MAX still fits: the temporary name does not grow with it.
func TestWriteAtomic_LongName(t *testing.T) {
	path := filepath.Join(t.TempDir(), strings.Repeat("n", 250))

	if err := WriteAtomic(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestWriteAtomic_CountsWrites(t *testing.T) {
	before := Writes()

	if err := WriteAtomic(filepath.Join(t.TempDir(), "f"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if Writes() != before+1 {
		t.Fatalf("Writes() = %d, want %d", Writes(), before+1)
	}
}

func TestMkdirAll_CreatesEachLevelAndRejectsAFile(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "a", "b", "c")

	if err := mkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := mkdirAll(dir, 0o700); err != nil {
		t.Fatalf("second mkdirAll: %v", err)
	}
	for _, d := range []string{filepath.Join(root, "a"), filepath.Join(root, "a", "b"), dir} {
		if fi := stat(t, d); !fi.IsDir() || fi.Mode().Perm() != 0o700 {
			t.Fatalf("%s: mode %v", d, fi.Mode())
		}
	}
	if err := mkdirAll(filepath.Join(aFile(t), "sub"), 0o700); err == nil {
		t.Fatal("mkdirAll under a regular file succeeded")
	}
	if err := mkdirAll(aFile(t), 0o700); err == nil {
		t.Fatal("mkdirAll over a regular file succeeded")
	}
}

// Sweep deletes what a killed process left, once it is old enough not to be in use.
func TestSweep_RemovesOldLeftovers(t *testing.T) {
	dir := t.TempDir()
	old := time.Now().Add(-2 * time.Hour)
	for _, name := range []string{tempPrefix + "a", unpackPrefix + "b", tempPrefix + "new", "keep"} {
		path := filepath.Join(dir, name)
		if strings.HasPrefix(name, unpackPrefix) {
			if err := os.MkdirAll(filepath.Join(path, "v"), 0o700); err != nil {
				t.Fatal(err)
			}
		} else if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if name != tempPrefix+"new" {
			if err := os.Chtimes(path, old, old); err != nil {
				t.Fatal(err)
			}
		}
	}

	Sweep(time.Hour, dir, filepath.Join(dir, "missing"))

	entries, _ := os.ReadDir(dir)
	var left []string
	for _, e := range entries {
		left = append(left, e.Name())
	}
	if strings.Join(left, ",") != tempPrefix+"new,keep" {
		t.Fatalf("left = %v", left)
	}
}
