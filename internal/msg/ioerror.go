package msg

import (
	"errors"
	"io/fs"
	"os"
	"syscall"
)

// IOError reports a failed operation on a file or stream as state.io_failed: action is a
// catalog verb such as Text("io.write", nil), path the file or a stream name such as
// Text("io.stdout", nil), and the reason the system's own wording ("permission denied").
// An error that already has a code is returned as it is. It lives here, beside the catalog,
// so ui and state both report system failures the same way without depending on each other.
func IOError(action, path string, err error) error {
	if err == nil {
		return nil
	}
	var e *Error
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
	return New("state.io_failed", map[string]string{"action": action, "path": path, "reason": reason})
}
