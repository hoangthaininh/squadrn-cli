package cli

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/shim"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
	"github.com/hoangthaininh/squadrn-cli/internal/ui"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// vscodeWrapperKey is the setting of the Claude Code extension that names the program
// that starts Claude Code; the extension passes its bundled binary as the first argument
// (VS Code docs, "Extension settings").
const vscodeWrapperKey = "claudeCode.claudeProcessWrapper"

// vscodeEditors are the folders VS Code and its forks keep their user settings in.
var vscodeEditors = []string{"Code", "Code - Insiders", "VSCodium", "Cursor", "Windsurf"}

// editorSettings is the user settings.json of one editor.
type editorSettings struct{ editor, path string }

// vscodeSettings lists the settings file of each editor, whether or not it exists: under
// Application Support on macOS, under the XDG config folder elsewhere.
func (a *app) vscodeSettings(home string) []editorSettings {
	base := filepath.Join(home, ".config")
	if v := a.getenv("XDG_CONFIG_HOME"); filepath.IsAbs(v) {
		base = v
	}
	if runtime.GOOS == "darwin" {
		base = filepath.Join(home, "Library", "Application Support")
	}
	out := make([]editorSettings, 0, len(vscodeEditors))
	for _, e := range vscodeEditors {
		out = append(out, editorSettings{editor: e, path: filepath.Join(base, e, "User", "settings.json")})
	}
	return out
}

func (a *app) newIDECmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "ide",
		Short:   msg.Text("help.ide.short", nil),
		Example: msg.Text("help.ide.examples", nil),
		Args:    unknownCommand,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	vscode := &cobra.Command{
		Use:     "vscode",
		Short:   msg.Text("help.ide.vscode.short", nil),
		Example: msg.Text("help.ide.vscode.examples", nil),
		Args:    unknownCommand,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	var dryRun bool
	install := &cobra.Command{
		Use:     "install",
		Short:   msg.Text("help.ide.vscode.install.short", nil),
		Example: msg.Text("help.ide.vscode.install.examples", nil),
		Args:    unknownCommand,
		RunE: func(*cobra.Command, []string) error {
			return a.runIDEInstall(dryRun)
		},
	}
	uninstall := &cobra.Command{
		Use:     "uninstall",
		Short:   msg.Text("help.ide.vscode.uninstall.short", nil),
		Example: msg.Text("help.ide.vscode.uninstall.examples", nil),
		Args:    unknownCommand,
		RunE: func(*cobra.Command, []string) error {
			return a.runIDEUninstall(dryRun)
		},
	}
	for _, c := range []*cobra.Command{install, uninstall} {
		f := c.Flags()
		f.BoolVar(&dryRun, "dry-run", false, msg.Text("help.flag.dry_run", nil))
		f.BoolVarP(&a.yes, "yes", "y", false, msg.Text("help.flag.yes", nil))
		f.BoolVarP(&a.quiet, "quiet", "q", false, msg.Text("help.flag.quiet", nil))
		a.jsonFlag(c)
	}
	status := &cobra.Command{
		Use:     "status",
		Short:   msg.Text("help.ide.vscode.status.short", nil),
		Example: msg.Text("help.ide.vscode.status.examples", nil),
		Args:    unknownCommand,
		RunE: func(*cobra.Command, []string) error {
			return a.runIDEStatus()
		},
	}
	a.jsonFlag(status)
	vscode.AddCommand(install, status, uninstall)
	cmd.AddCommand(vscode)
	return cmd
}

// ideSetup is what the three commands share: the folders, the wrapper link and its value.
type ideSetup struct {
	home    string
	dirs    xdg.Dirs
	wrapper string // the claude-ide link in the shim folder
	value   string // its JSON encoding, the setting's value
}

func (a *app) ideSetup() (ideSetup, error) {
	home, err := xdg.Home(a.getenv)
	if err != nil {
		return ideSetup{}, msg.New("state.no_home", nil)
	}
	s := ideSetup{home: home, dirs: xdg.DirsFor(home, a.getenv)}
	s.wrapper = filepath.Join(agent.ShimDir(s.dirs), shim.IDEName)
	b, _ := json.Marshal(s.wrapper)
	s.value = string(b)
	return s, nil
}

// readEditorSettings reads an editor's settings and the setting's raw value; ok is false when the
// file does not exist.
func readEditorSettings(path string) (data, value string, set, ok bool, err error) {
	b, err := os.ReadFile(path) //nolint:gosec // the user's editor settings
	if errors.Is(err, fs.ErrNotExist) {
		return "", "", false, false, nil
	}
	if err != nil {
		return "", "", false, false, msg.IOError(msg.Text("io.read", nil), path, err)
	}
	value, set, err = jsoncGet(string(b), vscodeWrapperKey)
	if err != nil && len(b) == 0 {
		err = nil
	}
	return string(b), value, set, true, err
}

// writeSettings writes data over an editor's settings, through a link, keeping the file's
// mode. The plan was made from before; a file the editor saved since is left as it is, with
// state.file_changed, as Apply does.
func writeSettings(path, before, data string) error {
	target := path
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		target = resolved
	}
	cur, err := os.ReadFile(target) //nolint:gosec // the user's editor settings
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return msg.IOError(msg.Text("io.read", nil), path, err)
	}
	if err != nil || string(cur) != before {
		return msg.New("state.file_changed", map[string]string{"path": path})
	}
	mode := fs.FileMode(0o644)
	if fi, err := os.Stat(target); err == nil {
		mode = fi.Mode().Perm()
	}
	return state.WriteAtomic(target, []byte(data), mode)
}

// setWrapper writes e, which sets the wrapper to value, and records it in m. A setting that was
// not there is recorded first: a crash in between leaves a record of a value that is not in
// the file, which install and uninstall see by its hash, never a value uninstall does not know
// (INV-5). Over a value squadrn wrote before, the file goes first: until it is written, the
// record must keep matching the old value.
func setWrapper(m *state.Manifest, e editorEdit, value string) error {
	record := func() error {
		m.RecordKey(e.path, vscodeWrapperKey, []byte(value))
		return m.Save()
	}
	if _, replaces, _ := jsoncGet(e.before, vscodeWrapperKey); replaces {
		if err := writeSettings(e.path, e.before, e.data); err != nil {
			return err
		}
		return record()
	}
	if err := record(); err != nil {
		return err
	}
	return writeSettings(e.path, e.before, e.data)
}

// runIDEInstall points every installed editor at the claude-ide link, so a session the
// extension starts gets the account of the folder's workspace. It edits only settings files
// that exist, sets a value only where none is set or where the one squadrn wrote is still
// there, and records each key in the manifest.
func (a *app) runIDEInstall(dryRun bool) error {
	s, err := a.ideSetup()
	if err != nil {
		return err
	}
	p := a.printer()
	m, release, err := a.ideManifest(s, dryRun)
	if err != nil {
		return err
	}
	defer release()
	var edits []editorEdit
	found := 0
	for _, e := range a.vscodeSettings(s.home) {
		data, value, set, ok, err := readEditorSettings(e.path)
		switch {
		case err != nil && errors.Is(err, errJSONC):
			p.WarnLine(msg.Text("ide.unreadable", map[string]string{"file": p.Path(e.path)}))
			continue
		case err != nil:
			return err
		case !ok:
			continue
		}
		found++
		entry, recorded := m.RecordedKey(e.path, vscodeWrapperKey)
		if set && value == s.value {
			if recorded { // after a crash, the record may still hold the value this one replaced
				m.RecordKey(e.path, vscodeWrapperKey, []byte(value))
			}
			continue
		}
		if set && !recorded {
			p.WarnLine(msg.Text("ide.other_value", map[string]string{"file": p.Path(e.path)}))
			continue
		}
		if set && state.ValueHash([]byte(value)) != entry.After {
			p.WarnLine(msg.Text("ide.changed", map[string]string{"file": p.Path(e.path)}))
			continue
		}
		out, err := jsoncSet(data, vscodeWrapperKey, s.value)
		if err != nil {
			p.WarnLine(msg.Text("ide.unreadable", map[string]string{"file": p.Path(e.path)}))
			continue
		}
		edits = append(edits, editorEdit{e.path, data, out})
	}
	if found == 0 {
		p.Line(msg.Text("ide.none_found", nil))
		return a.ideResult(nil, 0, dryRun)
	}
	if len(edits) == 0 {
		// The settings are in place; the link may still point at a binary an upgrade removed.
		if !dryRun {
			if err := ideLink(s, a.getenv("PATH")); err != nil {
				return err
			}
			if err := m.Save(); err != nil {
				return err
			}
		}
		p.Line(msg.Text("ide.already", nil))
		return a.ideResult(nil, 0, dryRun)
	}
	p.Line(msg.Text("ide.install_plan", map[string]string{"key": vscodeWrapperKey, "wrapper": p.Path(s.wrapper)}))
	for _, e := range edits {
		p.Line("  " + p.Path(e.path))
	}
	if dryRun {
		p.Line(msg.Text("apply.dry_run", nil))
		return a.ideResult(edits, 0, true)
	}
	ok, err := p.Confirm(msg.Text("ide.confirm", nil), false)
	if err != nil {
		return err
	}
	if !ok {
		return ui.ErrDeclined
	}
	if err := ideLink(s, a.getenv("PATH")); err != nil {
		return err
	}
	for _, e := range edits {
		if err := setWrapper(m, e, s.value); err != nil {
			return err
		}
	}
	p.Line(msg.Text("ide.installed", map[string]string{"count": strconv.Itoa(len(edits))}))
	p.Line(msg.Text("ide.reload", nil))
	return a.ideResult(edits, len(edits), false)
}

// runIDEUninstall removes the setting from every file where squadrn set it and the value is
// still squadrn's; a value the user changed since stays, and squadrn forgets it.
func (a *app) runIDEUninstall(dryRun bool) error {
	s, err := a.ideSetup()
	if err != nil {
		return err
	}
	p := a.printer()
	m, release, err := a.ideManifest(s, dryRun)
	if err != nil {
		return err
	}
	defer release()
	var edits []editorEdit
	var forget []string
	kept := 0
	for _, e := range a.vscodeSettings(s.home) {
		entry, ours := m.RecordedKey(e.path, vscodeWrapperKey)
		if !ours {
			continue
		}
		data, value, set, ok, err := readEditorSettings(e.path)
		if errors.Is(err, errJSONC) {
			// The value may still be there: keep the record and the link it points to.
			p.WarnLine(msg.Text("ide.unreadable", map[string]string{"file": p.Path(e.path)}))
			kept++
			continue
		}
		if err != nil {
			return err
		}
		if !ok || !set || state.ValueHash([]byte(value)) != entry.After {
			if ok && set {
				p.WarnLine(msg.Text("ide.changed", map[string]string{"file": p.Path(e.path)}))
			}
			forget = append(forget, e.path)
			continue
		}
		out, _, err := jsoncRemove(data, vscodeWrapperKey)
		if err != nil {
			return err
		}
		edits = append(edits, editorEdit{e.path, data, out})
	}
	if len(edits) == 0 && len(forget) == 0 {
		if kept == 0 {
			p.Line(msg.Text("ide.nothing", nil))
		}
		return a.ideResult(nil, 0, dryRun)
	}
	if len(edits) > 0 {
		p.Line(msg.Text("ide.uninstall_plan", map[string]string{"key": vscodeWrapperKey}))
		for _, e := range edits {
			p.Line("  " + p.Path(e.path))
		}
	}
	if dryRun {
		p.Line(msg.Text("apply.dry_run", nil))
		return a.ideResult(edits, 0, true)
	}
	if len(edits) > 0 {
		ok, err := p.Confirm(msg.Text("ide.confirm", nil), false)
		if err != nil {
			return err
		}
		if !ok {
			return ui.ErrDeclined
		}
	}
	for _, path := range forget {
		m.ForgetKey(path, vscodeWrapperKey)
	}
	for _, e := range edits {
		if err := writeSettings(e.path, e.before, e.data); err != nil {
			return err
		}
		m.ForgetKey(e.path, vscodeWrapperKey)
		if err := m.Save(); err != nil {
			return err
		}
	}
	if err := m.Save(); err != nil {
		return err
	}
	if kept == 0 {
		if err := os.Remove(s.wrapper); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return msg.IOError(msg.Text("io.delete", nil), s.wrapper, err)
		}
	}
	if len(edits) > 0 {
		p.Line(msg.Text("ide.uninstalled", map[string]string{"count": strconv.Itoa(len(edits))}))
	}
	if len(forget) > 0 {
		p.Line(msg.Text("ide.forgot", map[string]string{"count": strconv.Itoa(len(forget))}))
	}
	return a.ideResult(edits, len(edits), false)
}

// ideResult prints the JSON result of ide vscode install or uninstall: the settings files it
// edits, or would edit on a dry run, and how many it changed (ADR 0042).
func (a *app) ideResult(edits []editorEdit, applied int, dryRun bool) error {
	if !a.json {
		return nil
	}
	files := make([]string, len(edits))
	for i, e := range edits {
		files[i] = e.path
	}
	return a.printer().JSON(a.command, map[string]any{"files": files, "applied": applied, "dry_run": dryRun}, nil)
}

// ideManifest takes the lock, unless this is a dry run, and loads the manifest.
func (a *app) ideManifest(s ideSetup, dryRun bool) (*state.Manifest, func(), error) {
	release := func() {}
	if !dryRun {
		var err error
		if release, err = state.Lock(s.dirs.State, lockWait); err != nil {
			return nil, nil, err
		}
	}
	m, err := state.LoadManifest(s.dirs.State)
	if err != nil {
		release()
		return nil, nil, err
	}
	return m, release, nil
}

// runIDEStatus shows, for each editor with a settings file, what the setting holds.
func (a *app) runIDEStatus() error {
	s, err := a.ideSetup()
	if err != nil {
		return err
	}
	p := a.printer()
	list := []map[string]any{}
	var rows [][]string
	for _, e := range a.vscodeSettings(s.home) {
		_, value, set, ok, err := readEditorSettings(e.path)
		if !ok && err == nil {
			continue
		}
		label := msg.Text("field.none", nil)
		switch {
		case err != nil:
			label = msg.Text("ide.value.unreadable", nil)
		case set && value == s.value:
			label = msg.Text("ide.value.squadrn", nil)
		case set:
			label = msg.Text("ide.value.other", nil)
		}
		var raw any
		if set {
			var v any
			if json.Unmarshal([]byte(value), &v) == nil {
				raw = v
			}
		}
		list = append(list, map[string]any{"editor": e.editor, "file": e.path, "value": raw, "squadrn": set && value == s.value, "readable": err == nil})
		rows = append(rows, []string{e.editor, p.Path(e.path), label})
	}
	if a.json {
		return p.JSON(a.command, map[string]any{"editors": list}, nil)
	}
	if len(rows) == 0 {
		p.Line(msg.Text("ide.none_found", nil))
		return nil
	}
	p.Table([]string{msg.Text("field.editor", nil), msg.Text("field.file", nil), msg.Text("field.setting", nil)}, rows)
	return nil
}

// ideLink makes the claude-ide link point at this binary, as sync does for claude and codex.
func ideLink(s ideSetup, pathEnv string) error {
	if c, changed := linkChange(s.wrapper, shim.HookBinary(selfPath(), pathEnv)); changed {
		return c.Do()
	}
	return nil
}

// selfPath is this executable, "" when the system cannot say.
func selfPath() string {
	self, _ := os.Executable()
	return self
}
