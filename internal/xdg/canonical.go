package xdg

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
)

// maxLinks bounds how many dangling symlinks Canonical follows, like the kernel's ELOOP limit.
const maxLinks = 40

// Canonical returns path as an absolute, clean path with symlinks resolved. When the tail
// does not exist yet, the longest existing prefix is resolved and the rest appended; a
// dangling symlink on the way, such as one into an unmounted volume, is still followed.
func Canonical(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	links := 0
	return canonical(abs, &links)
}

// canonical resolves the absolute path abs; links counts the dangling symlinks followed so
// far across the recursion, so a loop fails with ELOOP.
func canonical(abs string, links *int) (string, error) {
	existing, tail := abs, ""
	for {
		resolved, err := filepath.EvalSymlinks(existing)
		if err == nil {
			return filepath.Join(resolved, tail), nil
		}
		parent := filepath.Dir(existing)
		if !errors.Is(err, fs.ErrNotExist) || parent == existing {
			return "", err
		}
		if target, lerr := os.Readlink(existing); lerr == nil {
			if *links++; *links > maxLinks {
				return "", &fs.PathError{Op: "canonical", Path: abs, Err: syscall.ELOOP}
			}
			if !filepath.IsAbs(target) {
				// A relative target, ".." included, starts from where the link really is,
				// as the kernel resolves it, not from the path that led to it.
				realParent, err := canonical(parent, links)
				if err != nil {
					return "", err
				}
				target = filepath.Join(realParent, target)
			}
			existing = filepath.Clean(target)
			continue
		}
		tail = filepath.Join(filepath.Base(existing), tail)
		existing = parent
	}
}

// Contains reports whether path is root or lies under it, comparing whole directory names.
// Both arguments should be canonical. macOS file systems are case-insensitive by default,
// so there the comparison ignores case. Known limits: strings.ToLower approximates APFS
// case folding, a case-sensitive APFS volume is still compared without case, and names are
// not Unicode-normalized, so "Café" typed in NFC and the same name in NFD do not match.
func Contains(root, path string) bool {
	return contains(root, path, runtime.GOOS == "darwin")
}

func contains(root, path string, foldCase bool) bool {
	root, path = filepath.Clean(root), filepath.Clean(path)
	if foldCase {
		root, path = strings.ToLower(root), strings.ToLower(path)
	}
	if root == path {
		return true
	}
	if !strings.HasSuffix(root, string(os.PathSeparator)) {
		root += string(os.PathSeparator)
	}
	return strings.HasPrefix(path, root)
}
