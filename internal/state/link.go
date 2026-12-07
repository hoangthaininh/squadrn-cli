package state

import (
	"crypto/rand"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// linkHash stands for a symlink in the manifest and the journal: the hash of its target,
// apart from the hash of any file content.
func linkHash(target string) string { return hashOf([]byte("symlink\x00" + target)) }

// Link makes path a symlink to target atomically: it creates the link under a temporary
// name in the same directory, renames it over path and fsyncs the directory.
func Link(path, target string) error {
	return writeErr(path, link(path, target))
}

func link(path, target string) error {
	dir := filepath.Dir(path)
	if err := mkdirAll(dir, dirMode); err != nil {
		return err
	}
	var tmp string
	for {
		tmp = filepath.Join(dir, tempPrefix+rand.Text()[:12])
		err := os.Symlink(target, tmp)
		if err == nil {
			break
		}
		if !errors.Is(err, fs.ErrExist) {
			return err
		}
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	writes.Add(1)
	return syncDirRaw(dir)
}

// current is what a path holds now: a file's content and mode, or a link's target.
type current struct {
	exists bool
	link   bool
	dir    bool // a directory or another kind of file squadrn never writes
	target string
	data   []byte
	mode   fs.FileMode
}

func (c current) hash() string {
	switch {
	case !c.exists:
		return ""
	case c.link:
		return linkHash(c.target)
	}
	return hashOf(c.data)
}

func readCurrent(path string) (current, error) {
	fi, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return current{}, nil
	}
	if err != nil {
		return current{}, readErr(path, err)
	}
	switch {
	case fi.Mode()&fs.ModeSymlink != 0:
		target, err := os.Readlink(path)
		if err != nil {
			return current{}, readErr(path, err)
		}
		return current{exists: true, link: true, target: target}, nil
	case !fi.Mode().IsRegular():
		return current{exists: true, dir: true}, nil
	}
	data, mode, err := readWithMode(path)
	if err != nil {
		return current{}, readErr(path, err)
	}
	return current{exists: true, data: data, mode: mode}, nil
}
