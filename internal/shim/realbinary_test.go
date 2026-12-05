package shim

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRealBinary_SkipsShimsAndSelf(t *testing.T) {
	root := t.TempDir()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	mk := func(path string, mode os.FileMode) {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"), mode); err != nil {
			t.Fatal(err)
		}
	}
	shims := filepath.Join(root, "shims")
	mk(filepath.Join(shims, "claude"), 0o755)
	// The shim folder through a symlink, and written with a trailing slash.
	if err := os.Symlink(shims, filepath.Join(root, "shims-link")); err != nil {
		t.Fatal(err)
	}
	// squadrn installed under the agent's name by a link and by a hard link.
	if err := os.MkdirAll(filepath.Join(root, "linked"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(self, filepath.Join(root, "linked", "claude")); err != nil {
		t.Fatal(err)
	}
	hard := filepath.Join(root, "hard")
	if err := os.MkdirAll(hard, 0o700); err != nil {
		t.Fatal(err)
	}
	hardOK := os.Link(self, filepath.Join(hard, "claude")) == nil // another file system refuses
	mk(filepath.Join(root, "noexec", "claude"), 0o644)
	if err := os.MkdirAll(filepath.Join(root, "dir", "claude"), 0o700); err != nil {
		t.Fatal(err)
	}
	mk(filepath.Join(root, "real", "claude"), 0o755)

	path := ""
	for _, d := range []string{"", "relative", shims + "/", filepath.Join(root, "shims-link"), filepath.Join(root, "linked"), hard,
		filepath.Join(root, "noexec"), filepath.Join(root, "dir"), filepath.Join(root, "missing"), filepath.Join(root, "real")} {
		path += d + string(os.PathListSeparator)
	}
	got, err := RealBinary("claude", path, shims, self)
	if err != nil || got != filepath.Join(root, "real", "claude") {
		t.Fatalf("RealBinary() = %q, %v (hard link made: %v)", got, err, hardOK)
	}
}

func TestStripPath_RemovesEveryFormOfTheShimDir(t *testing.T) {
	root := t.TempDir()
	shims := filepath.Join(root, "shims")
	if err := os.MkdirAll(shims, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(shims, filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	in := shims + ":/usr/bin:" + shims + "/:" + filepath.Join(root, "link") + "::/bin"
	if got := StripPath(in, shims); got != "/usr/bin::/bin" {
		t.Fatalf("StripPath() = %q", got)
	}
	if got := StripPath("/usr/bin", ""); got != "/usr/bin" {
		t.Fatalf("StripPath without a shim dir = %q", got)
	}
}
