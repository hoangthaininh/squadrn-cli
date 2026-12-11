package state

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync/atomic"
	"syscall"
)

// tempPrefix names WriteAtomic's temporary files. It is short so a target name near the file
// system's limit still fits, and fixed so Recover can remove files a killed run left behind.
const tempPrefix = ".sqd-tmp-"

var writes atomic.Int64

// Writes counts the files this process has replaced or removed through the package, so a
// caller can tell whether anything changed since an earlier count.
func Writes() int64 { return writes.Load() }

// WriteAtomic replaces path with data: it writes a temporary file in the same directory,
// sets mode exactly (ignoring the umask), fsyncs the file, renames it over path and fsyncs
// the parent directory. A crash leaves either the old file or the new one. If path is a
// symlink, the link itself is replaced.
func WriteAtomic(path string, data []byte, mode fs.FileMode) error {
	return writeErr(path, writeAtomic(path, data, mode))
}

func writeAtomic(path string, data []byte, mode fs.FileMode) (err error) {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, tempPrefix+"*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer func() {
		if err != nil {
			_ = f.Close()
			_ = os.Remove(tmp)
		}
	}()
	if _, err = f.Write(data); err != nil {
		return err
	}
	if err = f.Chmod(mode); err != nil {
		return err
	}
	// On darwin, File.Sync issues F_FULLFSYNC, which also flushes the drive cache.
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = os.Rename(tmp, path); err != nil {
		return err
	}
	writes.Add(1)
	return syncDir(dir)
}

// MkdirAll creates dir and its missing parents with mode, durably, for a folder squadrn
// owns outside a plan, such as the usage readings the status line records.
func MkdirAll(dir string, mode fs.FileMode) error { return mkdirAll(dir, mode) }

// mkdirAll creates dir and any missing parents with mode, fsyncing the parent of each
// directory it creates: a file synced inside a new directory is lost in a power cut unless
// the directory's own entry is durable too.
func mkdirAll(dir string, mode fs.FileMode) error {
	if fi, err := os.Stat(dir); err == nil { //nolint:gosec // dir comes from squadrn's own plan, never from untrusted input
		if !fi.IsDir() {
			return createErr(dir, syscall.ENOTDIR)
		}
		return nil
	}
	parent := filepath.Dir(dir)
	if parent != dir {
		if err := mkdirAll(parent, mode); err != nil {
			return err
		}
	}
	if err := os.Mkdir(dir, mode); err != nil { //nolint:gosec // dir comes from squadrn's own plan, never from untrusted input
		if errors.Is(err, fs.ErrExist) {
			return nil
		}
		return createErr(dir, err)
	}
	return syncDir(parent)
}

// syncDir makes a rename or removal in dir durable. File systems that cannot sync a
// directory report EINVAL or ENOTSUP; the rename is still atomic there.
func syncDir(dir string) error {
	return writeErr(dir, syncDirRaw(dir))
}

// SyncDir makes a rename or removal in dir durable and returns the system's error as it
// is, for a caller that reports it its own way, such as the shim unpacking the core plugin.
func SyncDir(dir string) error { return syncDirRaw(dir) }

func syncDirRaw(dir string) error {
	d, err := os.Open(dir) //nolint:gosec // dir is the parent of a path squadrn just wrote
	if err != nil {
		return err
	}
	err = d.Sync()
	if errors.Is(err, syscall.EINVAL) || errors.Is(err, syscall.ENOTSUP) {
		err = nil
	}
	if cerr := d.Close(); err == nil {
		err = cerr
	}
	return err
}
