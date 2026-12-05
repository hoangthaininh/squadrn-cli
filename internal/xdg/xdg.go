// Package xdg resolves squadrn's XDG directories, expands ~ and compares paths.
package xdg

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

const appName = "squadrn"

// Dirs are squadrn's own directories, already joined with the application name.
type Dirs struct {
	Config string // ~/.config/squadrn
	Data   string // ~/.local/share/squadrn
	State  string // ~/.local/state/squadrn
}

// ErrNoHome is returned by Home when $HOME is empty or relative; callers report it as
// state.no_home. xdg imports no internal package, so the catalog error is not built here.
var ErrNoHome = errors.New("home is not an absolute path")

// Home returns $HOME, cleaned. An empty or relative value is ErrNoHome: every squadrn path
// is built from it, and a relative one would put the lock, the manifest and backups under
// the current directory, which may be a user's repository.
func Home(getenv func(string) string) (string, error) {
	home := getenv("HOME")
	if !filepath.IsAbs(home) {
		return "", ErrNoHome
	}
	return filepath.Clean(home), nil
}

// DirsFor resolves the directories for home, an absolute path from Home. SQUADRN_HOME gathers all three under one root;
// otherwise XDG_*_HOME is honored when absolute, as the XDG Base Directory spec requires.
func DirsFor(home string, getenv func(string) string) Dirs {
	if root := getenv("SQUADRN_HOME"); filepath.IsAbs(root) {
		return Dirs{
			Config: filepath.Join(root, "config"),
			Data:   filepath.Join(root, "data"),
			State:  filepath.Join(root, "state"),
		}
	}
	base := func(key string, fallback ...string) string {
		if v := getenv(key); filepath.IsAbs(v) {
			return filepath.Join(v, appName)
		}
		return filepath.Join(append(append([]string{home}, fallback...), appName)...)
	}
	return Dirs{
		Config: base("XDG_CONFIG_HOME", ".config"),
		Data:   base("XDG_DATA_HOME", ".local", "share"),
		State:  base("XDG_STATE_HOME", ".local", "state"),
	}
}

// Expand replaces a leading "~" or "~/" with home; "~user" forms are left unchanged, and so
// is every path when home is not absolute.
func Expand(path, home string) string {
	if !filepath.IsAbs(home) {
		return path
	}
	if path == "~" {
		return home
	}
	if rest, ok := strings.CutPrefix(path, "~"+string(os.PathSeparator)); ok {
		return filepath.Join(home, rest)
	}
	return path
}

// Abbreviate shows a path under home with a leading "~", the form used in output. A home
// that is not absolute, or is "/" as in some containers, abbreviates nothing.
func Abbreviate(path, home string) string {
	if !filepath.IsAbs(home) || filepath.Clean(home) == string(os.PathSeparator) {
		return path
	}
	if path == home {
		return "~"
	}
	if rest, ok := strings.CutPrefix(path, strings.TrimSuffix(home, string(os.PathSeparator))+string(os.PathSeparator)); ok {
		return "~" + string(os.PathSeparator) + rest
	}
	return path
}
