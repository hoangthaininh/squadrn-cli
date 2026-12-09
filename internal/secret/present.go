package secret

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// ErrNotChecked is returned by Present for a backend it cannot ask without unlocking it.
var ErrNotChecked = errors.New("presence cannot be checked without reading the value")

// keychainNotFound is the exit status of security when no item matches.
const keychainNotFound = 44

// Present reports whether r names a secret that exists, without reading the value, so that
// sqd doctor never waits on a password prompt (ADR 0023):
//   - pass: the encrypted file exists in the store (PASSWORD_STORE_DIR, else ~/.password-store);
//   - keychain: security finds the item, without -w, which would print the password;
//   - env: the variable is set and not empty;
//   - 1Password: ErrNotChecked, since op may ask to sign in.
func Present(ctx context.Context, r Ref, getenv func(string) string, home string) (bool, error) {
	if !r.Valid() {
		return false, ErrInvalid
	}
	s, loc, _ := r.parse()
	switch s.backend {
	case BackendPass:
		store := getenv("PASSWORD_STORE_DIR")
		if !filepath.IsAbs(store) {
			store = filepath.Join(home, ".password-store")
		}
		_, err := os.Stat(filepath.Join(store, filepath.FromSlash(loc)+".gpg"))
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		return err == nil, err
	case BackendKeychain:
		service, account, _ := strings.Cut(loc, "/")
		// stdout carries the item's attributes, never the password; both streams are dropped.
		cmd := exec.CommandContext(ctx, "security", "find-generic-password", "-s", service, "-a", account) //nolint:gosec // a fixed program; the reference is arguments, never a shell
		err := cmd.Run()
		var exit *exec.ExitError
		switch {
		case err == nil:
			return true, nil
		case errors.As(err, &exit) && exit.ExitCode() == keychainNotFound:
			return false, nil
		case errors.Is(err, exec.ErrNotFound):
			return false, ErrNotInstalled
		}
		if ctx.Err() != nil {
			return false, ErrTimeout
		}
		return false, err
	case BackendEnv:
		return getenv(loc) != "", nil
	}
	return false, ErrNotChecked
}
