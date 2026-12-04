package state

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

const lockPoll = 50 * time.Millisecond

// Lock takes the exclusive lock of stateDir, waiting up to wait for another holder to
// finish; after that it returns state.locked. The kernel drops the lock when the process
// exits, so a crashed command never leaves it behind. The caller must keep release and call
// it (defer release()); calling it again does nothing. The state dir is made private (0700),
// as it holds backups of the user's configuration.
func Lock(stateDir string, wait time.Duration) (release func(), err error) {
	if err := mkdirAll(stateDir, dirMode); err != nil {
		return nil, err
	}
	if err := os.Chmod(stateDir, dirMode); err != nil { //nolint:gosec // stateDir is squadrn's own state directory
		return nil, IOError(msg.Text("io.chmod", nil), stateDir, err)
	}
	path := filepath.Join(stateDir, lockFile)
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, privateMode) //nolint:gosec // stateDir is squadrn's own state directory
	if err != nil {
		return nil, createErr(path, err)
	}
	fd := int(f.Fd())
	deadline := time.Now().Add(wait)
	for {
		err := syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB)
		switch {
		case err == nil:
			// Once: a second call must not unlock whatever file now has the same descriptor.
			return sync.OnceFunc(func() {
				_ = syscall.Flock(fd, syscall.LOCK_UN)
				_ = f.Close()
			}), nil
		case errors.Is(err, syscall.EINTR):
			continue
		case !errors.Is(err, syscall.EWOULDBLOCK):
			_ = f.Close()
			return nil, IOError(msg.Text("io.lock", nil), path, err)
		}
		left := time.Until(deadline)
		if left <= 0 {
			_ = f.Close()
			return nil, msg.New("state.locked", nil)
		}
		time.Sleep(min(lockPoll, left))
	}
}
