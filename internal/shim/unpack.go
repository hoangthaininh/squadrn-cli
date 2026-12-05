package shim

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"text/template"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/assets"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// unpackPrefix differs from state's temporary prefix: the shim holds no lock, and Recover
// removes state's temporary files next to the files it knows.
const unpackPrefix = ".sqd-unpack-"

// binaryName is the name squadrn is installed under, next to its short name sqd.
const binaryName = "squadrn"

// Unpack makes sure core/<version>/plugins exists, writing the embedded plugin into a
// temporary folder and renaming it into place, so shims racing each other, or a crash,
// never leave half a plugin. Templates are rendered with binary, the squadrn that hooks run.
// Failing is msg "state.core_missing".
func Unpack(dirs xdg.Dirs, version, binary string) error {
	return unpack(dirs, version, binary, assets.Plugins())
}

func unpack(dirs xdg.Dirs, version, binary string, plugins fs.FS) error {
	target := agent.CoreDir(dirs, version) // core/<version>/plugins
	if _, err := os.Stat(target); err == nil {
		return nil
	}
	versionDir := filepath.Dir(target)
	core := filepath.Dir(versionDir)
	failed := func() error { return msg.New("state.core_missing", map[string]string{"version": version}) }
	if !filepath.IsAbs(binary) {
		return failed() // a hook that cannot run would stay in this version's folder
	}
	if err := os.MkdirAll(core, 0o700); err != nil {
		return failed()
	}
	tmp, err := os.MkdirTemp(core, unpackPrefix)
	if err != nil {
		return failed()
	}
	defer func() { _ = os.RemoveAll(tmp) }() // after a successful rename it is gone already
	if err := copyPlugins(filepath.Join(tmp, filepath.Base(target)), plugins, binary); err != nil {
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

// HookBinary is the squadrn path that hooks.json runs: the squadrn on pathEnv when it is the
// running binary, a path that survives a Homebrew upgrade (spec, sync step 1); else the
// running binary with links resolved, since the shim runs under a link named after the agent.
func HookBinary(self, pathEnv string) string {
	if selfInfo, err := os.Stat(self); err == nil {
		for _, dir := range filepath.SplitList(pathEnv) {
			if !filepath.IsAbs(dir) {
				continue
			}
			candidate := filepath.Join(dir, binaryName)
			if fi, err := os.Stat(candidate); err == nil && os.SameFile(fi, selfInfo) {
				return candidate
			}
		}
	}
	if resolved, err := filepath.EvalSymlinks(self); err == nil {
		return resolved
	}
	return self
}

// shellQuote quotes s for a POSIX shell, which runs hook commands.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// render fills a plugin template. Templates are JSON holding shell commands, so each value
// is shell-quoted, then escaped for a JSON string. .Binary is the squadrn hooks run; .Missing
// is the reason a hook command prints when that binary is gone. Claude Code 2.1.337 lets a
// prompt through when a hook exits 2 with the shell's own "No such file" message, so the
// command checks the binary itself (ADR 0017).
func render(name string, data []byte, binary string) ([]byte, error) {
	t, err := template.New(name).Option("missingkey=error").Parse(string(data))
	if err != nil {
		return nil, err
	}
	value := func(s string) (string, error) {
		quoted, err := json.Marshal(shellQuote(s))
		if err != nil {
			return "", err
		}
		return string(quoted[1 : len(quoted)-1]), nil
	}
	b, err := value(binary)
	if err != nil {
		return nil, err
	}
	missing, err := value(msg.Text("hook.binary_missing", map[string]string{"path": binary}))
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if err := t.Execute(&out, struct{ Binary, Missing string }{b, missing}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// copyPlugins writes every file of plugins under dir, a template rendered under its name
// without .tmpl, and syncs each one, so a power loss after the rename cannot leave empty
// files that would stay broken for this version.
func copyPlugins(dir string, plugins fs.FS, binary string) error {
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
		if base, ok := strings.CutSuffix(path, ".tmpl"); ok {
			if data, err = render(name, data, binary); err != nil {
				return err
			}
			path = base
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
