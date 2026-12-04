package state

import (
	"errors"
	"io/fs"
	"os"
	"syscall"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

// IOError reports a failed file operation as state.io_failed: action is a catalog verb such
// as msg.Text("io.write", nil), path the file, and the reason the system's own wording
// ("permission denied", "no space left on device"). An error that already has a code is
// returned as it is.
func IOError(action, path string, err error) error {
	if err == nil {
		return nil
	}
	var e *msg.Error
	if errors.As(err, &e) {
		return err
	}
	// The message names the path itself, so only the innermost reason is kept.
	reason := err.Error()
	var (
		errno   syscall.Errno
		pathErr *fs.PathError
		linkErr *os.LinkError
	)
	switch {
	case errors.As(err, &errno):
		reason = errno.Error()
	case errors.As(err, &pathErr):
		reason = pathErr.Err.Error()
	case errors.As(err, &linkErr):
		reason = linkErr.Err.Error()
	}
	return msg.New("state.io_failed", map[string]string{"action": action, "path": path, "reason": reason})
}

func readErr(path string, err error) error   { return IOError(msg.Text("io.read", nil), path, err) }
func writeErr(path string, err error) error  { return IOError(msg.Text("io.write", nil), path, err) }
func deleteErr(path string, err error) error { return IOError(msg.Text("io.delete", nil), path, err) }
func createErr(path string, err error) error { return IOError(msg.Text("io.create", nil), path, err) }
