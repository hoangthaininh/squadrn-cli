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

// Canonical returns path as an absolute, clean path with symlinks resolved. It walks the
// path one name at a time, as the kernel does, so "link/.." is the parent of the link's
// target, not the directory holding the link. A name that does not exist yet, and all below
// it, is kept as written; a dangling symlink on the way, such as one into an unmounted
// volume, is still followed.
func Canonical(path string) (string, error) {
	if !filepath.IsAbs(path) {
		wd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		// Not filepath.Join, which would fold ".." before any link is resolved.
		path = wd + string(os.PathSeparator) + path
	}
	links := 0
	return resolve(string(os.PathSeparator), path, &links)
}

// resolve appends the names of rest to base, a directory already resolved, following each
// symlink; links counts the links followed across the recursion, so a loop fails with ELOOP.
func resolve(base, rest string, links *int) (string, error) {
	for _, name := range strings.Split(rest, string(os.PathSeparator)) {
		switch name {
		case "", ".":
			continue
		case "..":
			base = filepath.Dir(base)
			continue
		}
		next := filepath.Join(base, name)
		fi, err := os.Lstat(next)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			base = next // nothing to resolve: kept as written
			continue
		case err != nil:
			return "", err
		case fi.Mode()&fs.ModeSymlink == 0:
			base = next
			continue
		}
		if *links++; *links > maxLinks {
			return "", &fs.PathError{Op: "canonical", Path: next, Err: syscall.ELOOP}
		}
		target, err := os.Readlink(next)
		if err != nil {
			return "", err
		}
		if filepath.IsAbs(target) {
			base = string(os.PathSeparator)
		}
		// A relative target starts from the directory that really holds the link.
		if base, err = resolve(base, target, links); err != nil {
			return "", err
		}
	}
	return base, nil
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
