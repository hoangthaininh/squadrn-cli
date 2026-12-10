package shim

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"text/template"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/assets"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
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
// A folder already there whose hooks.json differs from the rendered one, as after the binary
// moved or the file was damaged, is replaced. Failing is msg "state.core_missing".
func Unpack(dirs xdg.Dirs, version, binary string) error {
	return unpack(dirs, version, binary, assets.Plugins())
}

// hooksFile is the file Unpack compares to tell whether a core folder needs repair.
const hooksFile = "squadrn-core/hooks/hooks.json"

func unpack(dirs xdg.Dirs, version, binary string, plugins fs.FS) error {
	target := agent.CoreDir(dirs, version) // core/<version>/plugins
	_, statErr := os.Stat(target)
	present := statErr == nil
	failed := func() error {
		if present {
			return nil // the folder there still serves
		}
		return msg.New("state.core_missing", map[string]string{"version": version})
	}
	if !filepath.IsAbs(binary) {
		return failed() // a hook that cannot run would stay in this version's folder
	}
	files, err := pluginFiles(plugins, binary)
	if err != nil {
		return failed()
	}
	if present {
		got, err := os.ReadFile(filepath.Join(target, filepath.FromSlash(hooksFile))) //nolint:gosec // squadrn's own core folder
		if err == nil && bytes.Equal(got, files[hooksFile]) {
			return nil
		}
	}
	if err := placeCore(target, files, present); err != nil {
		if _, statErr := os.Stat(target); statErr == nil {
			return nil // another shim finished first
		}
		return failed()
	}
	return nil
}

// PluginFiles renders the embedded plugins for binary, the squadrn hooks run: each file by
// its slash-separated path under the plugins folder, a template under its name without
// .tmpl. Sync compares them with core/<version>/plugins and writes them with WriteCore.
func PluginFiles(binary string) (map[string][]byte, error) {
	return pluginFiles(assets.Plugins(), binary)
}

// WriteCore puts files in core/<version>/plugins as one rename, replacing a folder already
// there, so a shim starting meanwhile sees the old plugin or the new one, never part of it.
// Where the file system cannot swap two folders in one step, the folder is missing between
// two renames: a shim starting then unpacks it itself.
func WriteCore(dirs xdg.Dirs, version string, files map[string][]byte) error {
	target := agent.CoreDir(dirs, version)
	for range 2 {
		if err := placeCore(target, files, true); err != nil {
			return err
		}
		if CoreHolds(dirs, version, files) {
			return nil
		}
		// a shim unpacked another plugin into the gap between the renames: replace it again
	}
	return errors.New("the core plugin folder keeps changing")
}

// CoreHolds reports whether core/<version>/plugins holds exactly files, as PluginFiles
// names them.
func CoreHolds(dirs xdg.Dirs, version string, files map[string][]byte) bool {
	dir := agent.CoreDir(dirs, version)
	seen := 0
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		got, err := os.ReadFile(path) //nolint:gosec // squadrn's own core folder
		if want, ok := files[filepath.ToSlash(rel)]; err != nil || !ok || !bytes.Equal(got, want) {
			return errors.New("differs")
		}
		seen++
		return nil
	})
	return err == nil && seen == len(files)
}

func placeCore(target string, files map[string][]byte, replace bool) error {
	versionDir := filepath.Dir(target)
	core := filepath.Dir(versionDir)
	if err := os.MkdirAll(core, 0o700); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(core, unpackPrefix)
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }() // after a successful rename it is gone already
	if err := writeFiles(filepath.Join(tmp, filepath.Base(target)), files); err != nil {
		return err
	}
	if !replace {
		return os.Rename(tmp, versionDir)
	}
	// Swapping the two folders in one step leaves no moment without a plugin, so a session
	// that loads meanwhile still gets its hooks; the old folder ends up in tmp, which the
	// deferred removal deletes. Where the file system cannot swap, the old folder moves
	// aside first (ADR 0036).
	if fi, err := os.Lstat(versionDir); err == nil && fi.IsDir() && exchange(tmp, versionDir) == nil {
		return state.SyncDir(core)
	}
	var aside string
	if _, err := os.Lstat(versionDir); err == nil {
		old, err := os.MkdirTemp(core, unpackPrefix)
		if err != nil {
			return err
		}
		aside = filepath.Join(old, "v")
		if err := os.Rename(versionDir, aside); err != nil {
			_ = os.Remove(old)
			return err
		}
	}
	if err := os.Rename(tmp, versionDir); err != nil {
		if _, statErr := os.Stat(target); statErr == nil {
			// a shim unpacked this version in the gap; the next sync compares it again
			err = nil
		} else if aside != "" {
			_ = os.Rename(aside, versionDir) // put the old plugin back rather than none
		}
		if aside != "" {
			_ = os.RemoveAll(filepath.Dir(aside))
		}
		return err
	}
	if aside != "" {
		_ = os.RemoveAll(filepath.Dir(aside))
	}
	return state.SyncDir(core)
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

// pluginFiles reads every file of plugins, rendering each template under its name without
// .tmpl.
func pluginFiles(plugins fs.FS, binary string) (map[string][]byte, error) {
	files := map[string][]byte{}
	err := fs.WalkDir(plugins, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(plugins, name)
		if err != nil {
			return err
		}
		if base, ok := strings.CutSuffix(name, ".tmpl"); ok {
			if data, err = render(name, data, binary); err != nil {
				return err
			}
			name = base
		}
		files[name] = data
		return nil
	})
	return files, err
}

// writeFiles writes files under dir and syncs each one, so a power loss after the rename
// cannot leave empty files that would stay broken for this version.
func writeFiles(dir string, files map[string][]byte) error {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return err
		}
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // a fresh folder of squadrn's own
		if err != nil {
			return err
		}
		if _, err := f.Write(files[name]); err != nil {
			_ = f.Close()
			return err
		}
		if err := f.Sync(); err != nil {
			_ = f.Close()
			return err
		}
		if err := f.Close(); err != nil {
			return err
		}
	}
	return nil
}
