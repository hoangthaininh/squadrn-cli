package cli

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/shim"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
	"github.com/hoangthaininh/squadrn-cli/internal/ui"
	"github.com/hoangthaininh/squadrn-cli/internal/workspace"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

type uninstallOptions struct{ purge, dryRun bool }

func (a *app) newSelfCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "self",
		Short:   msg.Text("help.self.short", nil),
		Example: msg.Text("help.self.examples", nil),
		Args:    unknownCommand,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	var o uninstallOptions
	uninstall := &cobra.Command{
		Use:     "uninstall",
		Short:   msg.Text("help.self.uninstall.short", nil),
		Example: msg.Text("help.self.uninstall.examples", nil),
		Args:    unknownCommand,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return a.runSelfUninstall(cmd.Context(), o)
		},
	}
	f := uninstall.Flags()
	f.BoolVar(&o.purge, "purge", false, msg.Text("help.flag.purge", nil))
	f.BoolVar(&o.dryRun, "dry-run", false, msg.Text("help.flag.dry_run", nil))
	f.BoolVarP(&a.yes, "yes", "y", false, msg.Text("help.flag.yes", nil))
	f.BoolVarP(&a.quiet, "quiet", "q", false, msg.Text("help.flag.quiet", nil))
	a.jsonFlag(uninstall)
	cmd.AddCommand(uninstall)
	return cmd
}

// uninstallPlan is everything self uninstall takes away, worked out before anything is
// written (spec "Gỡ bỏ: sqd self uninstall").
type uninstallPlan struct {
	dirs     xdg.Dirs
	changes  state.Plan // what sync wrote, undone by the manifest: files, links and keys
	notices  []state.Notice
	lines    []state.LineRemoval
	editors  []editorEdit // editor settings that still hold squadrn's wrapper
	forget   []string     // editor settings changed since: squadrn only forgets them
	unread   []string     // editor settings squadrn cannot parse: left as they are
	trees    []string     // squadrn's own folders, deleted whole
	claude   []string     // Claude account folders whose background supervisor is stopped
	adopted  bool         // an account is the user's own ~/.claude: its supervisor is stopped too
	binary   []string     // the installed binary and its sqd link, deleted last
	backups  bool         // a file kept because the user changed it has a backup to keep
	accounts string       // the folder of account folders
	state    bool         // the state folder was there before this run
}

// editorEdit is a planned write of an editor's settings: data, planned from before.
type editorEdit struct{ path, before, data string }

// runSelfUninstall undoes what squadrn did to the machine (INV-5): it restores or deletes
// every file in the manifest that still holds what squadrn wrote, takes its line out of the
// shell startup file and its setting out of editors, stops the background sessions that
// run through the launcher, deletes its own folders, and last the binary it was installed
// as. Account folders stay unless --purge says otherwise; the profile and config.toml stay.
func (a *app) runSelfUninstall(ctx context.Context, o uninstallOptions) error {
	home, err := xdg.Home(a.getenv)
	if err != nil {
		return msg.New("state.no_home", nil)
	}
	dirs := xdg.DirsFor(home, a.getenv)
	p := a.printer()
	_, err = os.Lstat(dirs.State)
	hadState := err == nil // the lock is about to make the folder
	release := func() {}
	if !o.dryRun {
		if release, err = state.Lock(dirs.State, lockWait); err != nil {
			return err
		}
	}
	defer func() { release() }()
	m, err := state.LoadManifest(dirs.State)
	if err != nil {
		return err
	}
	if !o.dryRun {
		report, err := state.Recover(dirs.State, m)
		for _, path := range report.Conflicts {
			p.WarnLine(msg.Text("apply.recovery_conflict", map[string]string{"path": p.Path(path)}))
		}
		if err != nil {
			return err
		}
	}
	u, err := a.planUninstall(dirs, m, o, hadState)
	if err != nil {
		return err
	}
	u.adopted = workspace.SessionHomes(dirs, home).Adopted != ""
	if u.empty() {
		p.Line(msg.Text("apply.nothing", nil))
		if !hadState && !o.dryRun {
			if err := removeState(dirs.State, false); err != nil { // the lock file goes while still held
				return err
			}
		}
		return a.uninstallResult(nil, 0, o.dryRun)
	}
	u.show(p, o)
	if o.dryRun {
		p.Line(msg.Text("apply.dry_run", nil))
		return a.uninstallResult(u.display(), 0, true)
	}
	ok, err := p.Confirm(msg.Text("uninstall.confirm", nil), false)
	if err != nil {
		return err
	}
	if !ok {
		return ui.ErrDeclined
	}
	if o.purge && len(u.accountFolders()) > 0 {
		p.Line(msg.Text("uninstall.purge_hint", nil))
		ok, err := p.Confirm(msg.Text("uninstall.purge_confirm", map[string]string{"count": strconv.Itoa(len(u.accountFolders()))}), false)
		if err != nil {
			return err
		}
		if !ok {
			return ui.ErrDeclined
		}
	}
	if u.adopted {
		u.claude = append(u.claude, "")
	}
	a.stopSupervisors(ctx, p, u.claude, dirs)
	sig, stop := signal.NotifyContext(ctx, os.Interrupt)
	defer stop()
	if len(u.changes) > 0 {
		if err := u.changes.Apply(m, state.ApplyOptions{Stamp: time.Now(), Done: sig.Done()}); err != nil {
			if errors.Is(err, state.ErrInterrupted) {
				return ui.ErrCancelled
			}
			return err
		}
	}
	// Each edit outside Apply is saved to the manifest at once, so a later failure leaves a
	// manifest that matches the disk for the next run.
	for _, path := range u.forget {
		m.ForgetKey(path, vscodeWrapperKey)
	}
	if err := m.Save(); err != nil {
		return err
	}
	for _, e := range u.editors {
		if err := writeSettings(e.path, e.before, e.data); err != nil {
			return err
		}
		m.ForgetKey(e.path, vscodeWrapperKey)
		if err := m.Save(); err != nil {
			return err
		}
	}
	for _, l := range u.lines {
		if err := l.Do(m); err != nil {
			return err
		}
		if err := m.Save(); err != nil {
			return err
		}
	}
	for _, dir := range u.trees {
		if err := os.RemoveAll(dir); err != nil {
			return msg.IOError(msg.Text("io.delete", nil), dir, err)
		}
	}
	// The record of squadrn's folders goes with them (ADR 0043); a session left on a kept
	// account then finds them through $HOME again.
	anchor := filepath.Join(dirs.Data, xdg.AnchorFile)
	if err := os.Remove(anchor); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return msg.IOError(msg.Text("io.delete", nil), anchor, err)
	}
	// The lock file goes while still held: deleting it after the release could delete the
	// lock of a command that started meanwhile.
	if err := removeState(dirs.State, u.backups); err != nil {
		return err
	}
	release()
	release = func() {}
	_ = os.Remove(dirs.Data) // only when empty: account folders may still be there
	for _, path := range u.binary {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return msg.IOError(msg.Text("io.delete", nil), path, err)
		}
	}
	kept := u.binary == nil
	if u.backups {
		p.Line(msg.Text("uninstall.backups", map[string]string{"dir": p.Path(filepath.Join(dirs.State, "backups"))}))
	}
	p.Line(msg.Text("uninstall.done", nil))
	if kept {
		a.binaryNext(p)
	}
	done := u.display()
	return a.uninstallResult(done, len(done), false)
}

// uninstallResult prints the JSON result of self uninstall, in the shape sync uses: the
// changes, how many it applied, and whether it was a dry run (ADR 0042).
func (a *app) uninstallResult(pl state.Plan, applied int, dryRun bool) error {
	if !a.json {
		return nil
	}
	return a.printer().JSON(a.command, syncJSON(pl, applied, nil, dryRun), nil)
}

// planUninstall works out the whole uninstall from the manifest and the disk. The profile is
// not read: uninstall works on a machine whose profile is broken or gone.
func (a *app) planUninstall(dirs xdg.Dirs, m *state.Manifest, o uninstallOptions, hadState bool) (uninstallPlan, error) {
	u := uninstallPlan{dirs: dirs, accounts: agent.Homes{Dirs: dirs}.Root(), state: hadState}
	own := map[string]bool{} // paths uninstall handles itself, outside Reconcile
	var lines []state.Entry
	for _, e := range m.Entries {
		switch {
		case e.Line != "":
			own[e.Path] = true
			lines = append(lines, e)
		case e.JSONKey == vscodeWrapperKey:
			own[e.Path] = true
			if err := u.editor(e); err != nil {
				return u, err
			}
		}
	}
	var err error
	if u.lines, err = state.PlanLineRemovals(lines); err != nil {
		return u, err
	}
	changes, notices, err := state.Reconcile(nil, m, func(path string) bool { return !own[path] })
	if err != nil {
		return u, err
	}
	u.changes, u.notices = changes, notices
	for _, n := range notices {
		if o.purge && under(n.Path, u.accounts) {
			continue // --purge deletes the folder, so the backup would restore nothing
		}
		if i := slices.IndexFunc(m.Entries, func(e state.Entry) bool { return e.Path == n.Path && e.JSONKey == "" }); n.Key == "" && i >= 0 && m.Entries[i].Backup != "" {
			u.backups = true
		}
	}
	trees := []string{agent.ShimDir(dirs), filepath.Join(dirs.Data, "core"), filepath.Join(dirs.Data, "workspaces")}
	if o.purge {
		trees = append(trees, u.accounts)
	}
	for _, dir := range trees {
		if _, err := os.Lstat(dir); err != nil {
			continue
		}
		// A file the user changed is kept, so its folder is too; Apply takes out the rest.
		// --purge deletes account folders whole: the user confirmed losing them.
		if dir != u.accounts && slices.ContainsFunc(notices, func(n state.Notice) bool { return under(n.Path, dir) }) {
			continue
		}
		u.trees = append(u.trees, dir)
	}
	claudeDirs, _ := filepath.Glob(filepath.Join(u.accounts, string(profile.AgentClaude), "*"))
	for _, dir := range claudeDirs {
		if fi, err := os.Stat(dir); err == nil && fi.IsDir() {
			u.claude = append(u.claude, dir)
		}
	}
	u.binary = installedBinary(installMethod(version, executable()), executable(), a.installDir())
	return u, nil
}

// editor plans taking squadrn's wrapper out of one editor's settings, as ide vscode
// uninstall does: only a value still as squadrn wrote it goes.
func (u *uninstallPlan) editor(e state.Entry) error {
	data, value, set, ok, err := readEditorSettings(e.Path)
	switch {
	case errors.Is(err, errJSONC):
		u.unread = append(u.unread, e.Path) // the record goes with the state folder
		return nil
	case err != nil:
		return err
	case !ok || !set || state.ValueHash([]byte(value)) != e.After:
		u.forget = append(u.forget, e.Path)
		return nil
	}
	out, _, err := jsoncRemove(data, vscodeWrapperKey)
	if err != nil {
		return err
	}
	u.editors = append(u.editors, editorEdit{e.Path, data, out})
	return nil
}

// installDir is the folder install.sh installs into: SQUADRN_INSTALL_DIR as it is now, or
// ~/.local/bin; "" when HOME is not an absolute path, so no folder is taken for it.
func (a *app) installDir() string {
	if dir := a.getenv("SQUADRN_INSTALL_DIR"); filepath.IsAbs(dir) {
		return dir
	}
	home, err := xdg.Home(a.getenv)
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".local", "bin")
}

// installedBinary is what the install script put in place: the binary in its install folder
// and the sqd link next to it that points at it. A Homebrew or source build, or a release
// binary anywhere else (a package, a copy in /usr/local/bin), is left to its owner.
func installedBinary(method, exe, installDir string) []string {
	if method != methodInstaller || exe == "" || !sameFolder(filepath.Dir(exe), installDir) {
		return nil
	}
	out := []string{}
	link := filepath.Join(filepath.Dir(exe), "sqd")
	if fi, err := os.Lstat(link); err == nil && fi.Mode()&fs.ModeSymlink != 0 {
		target, err := filepath.EvalSymlinks(link)
		resolved, err2 := filepath.EvalSymlinks(exe)
		if err == nil && err2 == nil && target == resolved {
			out = append(out, link)
		}
	}
	return append(out, exe)
}

// sameFolder reports whether a and b name the same folder, links resolved.
func sameFolder(a, b string) bool {
	ra, errA := filepath.EvalSymlinks(a)
	rb, errB := filepath.EvalSymlinks(b)
	return errA == nil && errB == nil && ra == rb
}

// show prints the plan: one list of what changes, then what stays and why.
func (u uninstallPlan) show(p *ui.Printer, o uninstallOptions) {
	for _, l := range u.lines {
		if !l.Found {
			p.WarnLine(msg.Text("uninstall.line_gone", map[string]string{"path": p.Path(l.Entry.Path)}))
		}
	}
	display := u.display()
	for _, path := range u.forget {
		p.WarnLine(msg.Text("ide.changed", map[string]string{"file": p.Path(path)}))
	}
	for _, path := range u.unread {
		p.WarnLine(msg.Text("ide.unreadable", map[string]string{"file": p.Path(path)}))
	}
	p.Plan(display)
	u.showRest(p, o)
}

// display is every change uninstall makes, as one plan: the files sync wrote, the lines and
// editor settings it added, the folders and the binary it removes. --json lists the same.
func (u uninstallPlan) display() state.Plan {
	display := slices.Clone(u.changes)
	for _, l := range u.lines {
		if !l.Found {
			continue
		}
		action := state.ActionModify
		if l.Delete {
			action = state.ActionDelete
		}
		display = append(display, state.Change{Action: action, Path: l.Entry.Path})
	}
	for _, e := range u.editors {
		display = append(display, state.Change{Action: state.ActionModify, Path: e.path})
	}
	for _, dir := range u.trees {
		display = append(display, state.Change{Action: state.ActionDelete, Path: dir})
	}
	if u.state && !u.backups {
		display = append(display, state.Change{Action: state.ActionDelete, Path: u.dirs.State})
	}
	for _, path := range u.binary {
		display = append(display, state.Change{Action: state.ActionDelete, Path: path})
	}
	// Two lines taken out of one file are one change to it.
	seen := map[[2]string]bool{}
	merged := display[:0]
	for _, c := range display {
		c.Account, c.Workspace = "", ""
		key := [2]string{string(c.Action), c.Path}
		if c.Content == nil && c.Symlink == "" && seen[key] {
			continue
		}
		seen[key] = true
		merged = append(merged, c)
	}
	return merged
}

// showRest prints what follows the plan: the keys and files left as they are.
func (u uninstallPlan) showRest(p *ui.Printer, o uninstallOptions) {
	for _, n := range u.notices {
		if n.Key != "" {
			p.WarnLine(msg.Text("apply.kept_key", map[string]string{"key": n.Key, "path": p.Path(n.Path)}))
		} else {
			p.WarnLine(msg.Text("apply.kept", map[string]string{"path": p.Path(n.Path)}))
		}
	}
	if len(u.claude) > 0 {
		p.Line(msg.Text("uninstall.supervisors", map[string]string{"count": strconv.Itoa(len(u.claude))}))
	}
	if u.adopted {
		p.Line(msg.Text("uninstall.own_claude", nil))
	}
	if !o.purge && len(u.accountFolders()) > 0 {
		p.Line(msg.Text("uninstall.keep_accounts", map[string]string{"dir": p.Path(u.accounts)}))
	}
	if _, err := os.Stat(u.dirs.Config); err == nil {
		p.Line(msg.Text("uninstall.keep_config", map[string]string{"dir": p.Path(u.dirs.Config)}))
	}
}

// empty reports a machine with nothing of squadrn's left to take away.
func (u uninstallPlan) empty() bool {
	return len(u.changes) == 0 && len(u.lines) == 0 && len(u.editors) == 0 && len(u.forget) == 0 &&
		len(u.unread) == 0 && len(u.trees) == 0 && len(u.binary) == 0 && !u.state
}

// accountFolders lists the account folders, of every agent.
func (u uninstallPlan) accountFolders() []string {
	all, _ := filepath.Glob(filepath.Join(u.accounts, "*", "*"))
	var out []string
	for _, path := range all {
		if fi, err := os.Stat(path); err == nil && fi.IsDir() {
			out = append(out, path)
		}
	}
	return out
}

// stopSupervisors stops the background-session supervisor of each Claude account, with
// "claude daemon stop --any" under the account's CLAUDE_CONFIG_DIR, so that no process keeps
// running the launcher about to be deleted (Claude Code docs, CLI reference). The docs give
// no exit status for a stop with nothing running, but "claude daemon status" exits 1 then:
// a failed stop is reported only when status says a supervisor still runs. An empty folder is the
// user's own ~/.claude, which Claude Code uses with the variable unset (ADR 0079).
func (a *app) stopSupervisors(ctx context.Context, p *ui.Printer, accounts []string, dirs xdg.Dirs) {
	if len(accounts) == 0 {
		return
	}
	claude, err := shim.RealBinary("claude", a.getenv("PATH"), agent.ShimDir(dirs), selfPath())
	if err != nil || claude == "" {
		return // no Claude Code, no supervisor
	}
	h := agent.Host{Environ: os.Environ()}
	for _, dir := range accounts {
		vars, name := []agent.EnvVar{agent.Set("CLAUDE_CONFIG_DIR", dir)}, filepath.Base(dir)
		if dir == "" {
			vars, name = []agent.EnvVar{agent.Unset("CLAUDE_CONFIG_DIR")}, msg.Text("field.default_config_dir", nil)
		}
		_, code, err := h.Probe(ctx, claude, []string{"daemon", "stop", "--any"}, vars)
		if err == nil && code == 0 {
			continue
		}
		if _, code, err := h.Probe(ctx, claude, []string{"daemon", "status"}, vars); err == nil && code == 1 {
			continue
		}
		p.WarnLine(msg.Text("uninstall.supervisor_running", map[string]string{"account": name}))
	}
}

// removeState deletes squadrn's state folder: manifest, journal, lock, help cache, approved
// snapshots, the accounts sqd use picked (selected.json), and the backups unless a file the
// user changed still has one there.
func removeState(dir string, keepBackups bool) error {
	if !keepBackups {
		if err := os.RemoveAll(dir); err != nil {
			return msg.IOError(msg.Text("io.delete", nil), dir, err)
		}
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return msg.IOError(msg.Text("io.read", nil), dir, err)
	}
	for _, e := range entries {
		if e.Name() == "backups" {
			continue
		}
		path := filepath.Join(dir, e.Name())
		if err := os.RemoveAll(path); err != nil {
			return msg.IOError(msg.Text("io.delete", nil), path, err)
		}
	}
	return nil
}

// binaryNext tells how to remove a binary uninstall leaves to whoever installed it.
func (a *app) binaryNext(p *ui.Printer) {
	exe := executable()
	switch {
	case installMethod(version, exe) == methodHomebrew:
		p.Next(msg.Text("uninstall.homebrew", map[string]string{"cask": homebrewCask(exe)}))
	case exe != "":
		p.Line(msg.Text("uninstall.keep_binary", map[string]string{"path": p.Path(exe)}))
	}
}
