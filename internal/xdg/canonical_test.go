package xdg

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// INV-1, INV-2: matching works on canonical paths and respects directory boundaries.
func TestContains_DirectoryBoundary(t *testing.T) {
	tests := []struct {
		root, path string
		want       bool
	}{
		{"/a/b", "/a/b", true},
		{"/a/b", "/a/b/c", true},
		{"/a/b", "/a/bc", false},
		{"/a/b", "/a", false},
		{"/", "/a", true},
		{"/a/b/", "/a/b/c", true},
	}
	for _, tt := range tests {
		if got := contains(tt.root, tt.path, false); got != tt.want {
			t.Errorf("contains(%q, %q) = %v, want %v", tt.root, tt.path, got, tt.want)
		}
	}
}

func TestContains_CaseInsensitiveOnDarwin(t *testing.T) {
	if !contains("/Users/You/Code", "/users/you/code/acme", true) {
		t.Error("folded comparison should match paths that differ only in case")
	}
	if contains("/Users/You/Code", "/users/you/code/acme", false) {
		t.Error("exact comparison should not match paths that differ in case")
	}
	if contains("/Users/You/Code", "/users/you/codex", true) {
		t.Error("folded comparison must still respect directory boundaries")
	}
}

func TestCanonical_ResolvesSymlinks(t *testing.T) {
	dir := realTempDir(t)
	target := filepath.Join(dir, "real")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}

	got, err := Canonical(filepath.Join(link, "sub", "..", "."))
	if err != nil {
		t.Fatal(err)
	}
	if got != target {
		t.Fatalf("Canonical() = %q, want %q", got, target)
	}
}

func TestCanonical_KeepsMissingTail(t *testing.T) {
	dir := realTempDir(t)
	link := filepath.Join(dir, "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}

	got, err := Canonical(filepath.Join(link, "not", "yet"))
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "not", "yet"); got != want {
		t.Fatalf("Canonical() = %q, want %q", got, want)
	}
}

func TestCanonical_MakesRelativePathsAbsolute(t *testing.T) {
	got, err := Canonical(".")
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(got) {
		t.Fatalf("Canonical(.) = %q, want an absolute path", got)
	}
}

func TestContains_ExportedUsesPlatformRule(t *testing.T) {
	if !Contains("/a/b", "/a/b/c") || Contains("/a/b", "/a/bc") {
		t.Fatal("Contains must match subdirectories and reject siblings")
	}
}

func FuzzCanonicalPath(f *testing.F) {
	for _, seed := range []string{"", ".", "/", "~", "a/../../b", "/tmp//x/./y/", "/a/b\x00c", strings.Repeat("../", 40)} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, p string) {
		got, err := Canonical(p)
		if err != nil {
			return
		}
		if !filepath.IsAbs(got) || filepath.Clean(got) != got {
			t.Fatalf("Canonical(%q) = %q, want a clean absolute path", p, got)
		}
		again, err := Canonical(got)
		if err != nil || again != got {
			t.Fatalf("Canonical is not idempotent: %q -> %q -> %q (%v)", p, got, again, err)
		}
		if !Contains(got, got) {
			t.Fatalf("Contains(%q, itself) = false", got)
		}
	})
}

// realTempDir returns t.TempDir() with symlinks resolved; on macOS it lives under /private.
func realTempDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// A link whose target is missing (an unmounted volume) still resolves to where it points.
func TestCanonical_FollowsDanglingSymlink(t *testing.T) {
	dir := realTempDir(t)
	target := filepath.Join(dir, "volume", "code")
	link := filepath.Join(dir, "code")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	rel := filepath.Join(dir, "rel")
	if err := os.Symlink("volume/code", rel); err != nil {
		t.Fatal(err)
	}

	for _, p := range []string{link, rel} {
		got, err := Canonical(filepath.Join(p, "acme"))
		if err != nil {
			t.Fatal(err)
		}
		if want := filepath.Join(target, "acme"); got != want {
			t.Errorf("Canonical(%s/acme) = %q, want %q", p, got, want)
		}
	}
}

func TestCanonical_SymlinkLoopFails(t *testing.T) {
	dir := realTempDir(t)
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	if err := os.Symlink(b, a); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(a, b); err != nil {
		t.Fatal(err)
	}

	if _, err := Canonical(filepath.Join(a, "x")); err == nil {
		t.Fatal("Canonical resolved a symlink loop")
	}
}

// A dangling link reached through another link resolves ".." from where it really is, so
// the result is the same whether or not its volume is mounted (INV-1).
func TestCanonical_RelativeDanglingLinkStartsFromItsRealDirectory(t *testing.T) {
	dir := realTempDir(t)
	deep := filepath.Join(dir, "real", "deep")
	if err := os.MkdirAll(deep, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(deep, filepath.Join(dir, "l1")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../vol/code", filepath.Join(deep, "dang")); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "l1", "dang", "acme")

	unmounted, err := Canonical(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "real", "vol", "code"), 0o700); err != nil {
		t.Fatal(err)
	}
	mounted, err := Canonical(path)
	if err != nil {
		t.Fatal(err)
	}

	want := filepath.Join(dir, "real", "vol", "code", "acme")
	if unmounted != want || mounted != want {
		t.Fatalf("Canonical() = %q unmounted, %q mounted, want %q", unmounted, mounted, want)
	}
}

// ".." after a link leaves the link's target, as the kernel resolves it, not the directory
// that holds the link; folding ".." first would name a different directory.
func TestCanonical_DotDotAfterALinkLeavesItsTarget(t *testing.T) {
	root := realTempDir(t)
	for _, dir := range []string{"home", "other/dir", "other/x"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(root, "other", "dir"), filepath.Join(root, "home", "link")); err != nil {
		t.Fatal(err)
	}
	tests := map[string]string{
		"home/link/../x":              filepath.Join(root, "other", "x"),
		"home/missing/../link/../x":   filepath.Join(root, "other", "x"),
		"home/link/../missing/../x/y": filepath.Join(root, "other", "x", "y"),
	}
	for rel, want := range tests {
		got, err := Canonical(root + "/" + rel)
		if err != nil || got != want {
			t.Errorf("Canonical(%s) = %q, %v; want %q", rel, got, err, want)
		}
	}
}
