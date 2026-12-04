package state

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

const lockPoll = 50 * time.Millisecond

// Lock takes the exclusive lock of stateDir, waiting up to wait for another holder to
// finish; after that it returns state.locked. The kernel drops the lock when the process
// exits, so a crashed command never leaves it behind.
func Lock(stateDir string, wait time.Duration) (release func(), err error) {
	if err := os.MkdirAll(stateDir, dirMode); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(stateDir, lockFile), os.O_RDWR|os.O_CREATE, privateMode)
	if err != nil {
		return nil, err
	}
	fd := int(f.Fd())
	deadline := time.Now().Add(wait)
	for {
		err := syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB)
		switch {
		case err == nil:
			return func() {
				_ = syscall.Flock(fd, syscall.LOCK_UN)
				_ = f.Close()
			}, nil
		case errors.Is(err, syscall.EINTR):
			continue
		case !errors.Is(err, syscall.EWOULDBLOCK):
			_ = f.Close()
			return nil, err
		}
		left := time.Until(deadline)
		if left <= 0 {
			_ = f.Close()
			return nil, msg.New("state.locked", nil)
		}
		time.Sleep(min(lockPoll, left))
	}
}
