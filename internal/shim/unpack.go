package shim

import (
	"io/fs"
	"os"
	"path/filepath"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/assets"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// unpackPrefix differs from state's temporary prefix: the shim holds no lock, and Recover
// removes state's temporary files next to the files it knows.
const unpackPrefix = ".sqd-unpack-"

// Unpack makes sure core/<version>/plugins exists, writing the embedded plugin into a
// temporary folder and renaming it into place, so shims racing each other, or a crash,
// never leave half a plugin. Failing is msg "state.core_missing".
func Unpack(dirs xdg.Dirs, version string) error {
	return unpack(dirs, version, assets.Plugins())
}

func unpack(dirs xdg.Dirs, version string, plugins fs.FS) error {
	target := agent.CoreDir(dirs, version) // core/<version>/plugins
	if _, err := os.Stat(target); err == nil {
		return nil
	}
	versionDir := filepath.Dir(target)
	core := filepath.Dir(versionDir)
	failed := func() error { return msg.New("state.core_missing", map[string]string{"version": version}) }
	if err := os.MkdirAll(core, 0o700); err != nil {
		return failed()
	}
	tmp, err := os.MkdirTemp(core, unpackPrefix)
	if err != nil {
		return failed()
	}
	defer func() { _ = os.RemoveAll(tmp) }() // after a successful rename it is gone already
	if err := copyPlugins(filepath.Join(tmp, filepath.Base(target)), plugins); err != nil {
		return failed()
	}
	if err := os.Rename(tmp, versionDir); err != nil {
		if _, statErr := os.Stat(target); statErr == nil {
			return nil // another shim finished first
		}
		return failed()
	}
	return nil
}

// copyPlugins writes every file of plugins under dir and syncs each one, so a power loss
// after the rename cannot leave empty files that would stay broken for this version.
func copyPlugins(dir string, plugins fs.FS) error {
	return fs.WalkDir(plugins, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		path := filepath.Join(dir, filepath.FromSlash(name))
		if d.IsDir() {
			return os.MkdirAll(path, 0o700)
		}
		data, err := fs.ReadFile(plugins, name)
		if err != nil {
			return err
		}
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // a fresh folder of squadrn's own
		if err != nil {
			return err
		}
		if _, err := f.Write(data); err != nil {
			_ = f.Close()
			return err
		}
		if err := f.Sync(); err != nil {
			_ = f.Close()
			return err
		}
		return f.Close()
	})
}
