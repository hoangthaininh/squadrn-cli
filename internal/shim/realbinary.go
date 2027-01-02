package shim

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/hoangthaininh/squadrn-cli/internal/compat"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

// RealBinary finds the agent's own binary on PATH: the first regular, executable file named
// name, skipping relative and empty entries (a repository could plant one), the shim
// directory, and every file that is squadrn itself under another name, followed through
// links and hard links alike. When there is none it returns msg "dependency.missing".
func RealBinary(name, pathEnv, shimDir, self string) (string, error) {
	selfInfo, _ := os.Stat(self)
	for _, dir := range filepath.SplitList(pathEnv) {
		if !filepath.IsAbs(dir) || sameDir(dir, shimDir) {
			continue
		}
		candidate := filepath.Join(dir, name)
		fi, err := os.Stat(candidate)
		if err != nil || !fi.Mode().IsRegular() || fi.Mode().Perm()&0o111 == 0 {
			continue
		}
		if selfInfo != nil && os.SameFile(fi, selfInfo) || isShimScript(candidate) {
			continue
		}
		return candidate, nil
	}
	return "", missing(name)
}

// isShimScript reports whether the file at path is a shim, of this squadrn home or another one.
func isShimScript(path string) bool {
	f, err := os.Open(path) //nolint:gosec // a program on PATH, of which only the start is read
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	head := make([]byte, 64)
	n, _ := f.Read(head)
	return isScript(head[:n])
}

func missing(name string) error {
	return msg.New("dependency.missing", map[string]string{
		"name": name, "purpose": msg.Text("shim.purpose", nil), "install_url": installURL(name),
	})
}

func installURL(name string) string {
	a, _ := compat.For(name)
	return a.InstallURL
}

// StripPath removes every entry of pathEnv that is the shim directory, however it is
// written, so a child process never finds the shim again (INV-8).
func StripPath(pathEnv, shimDir string) string {
	entries := filepath.SplitList(pathEnv)
	kept := entries[:0]
	for _, dir := range entries {
		if !sameDir(dir, shimDir) {
			kept = append(kept, dir)
		}
	}
	return strings.Join(kept, string(os.PathListSeparator))
}

// sameDir compares two directories by name first, then by identity, so "~/x/shims/",
// a symlink to it and the folder itself all match.
func sameDir(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	if filepath.Clean(a) == filepath.Clean(b) {
		return true
	}
	ai, err := os.Stat(a)
	if err != nil {
		return false
	}
	bi, err := os.Stat(b)
	return err == nil && os.SameFile(ai, bi)
}
