package cli

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/compat"
	"github.com/hoangthaininh/squadrn-cli/internal/config"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/shim"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
	"github.com/hoangthaininh/squadrn-cli/internal/workspace"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

type initOptions struct {
	profileURL string
	template   bool
}

func (a *app) newInitCmd() *cobra.Command {
	var o initOptions
	cmd := &cobra.Command{
		Use:     "init",
		Short:   msg.Text("help.init.short", nil),
		Example: msg.Text("help.init.examples", nil),
		Args:    unknownCommand,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return a.runInit(cmd, o)
		},
	}
	f := cmd.Flags()
	f.StringVar(&o.profileURL, "profile", "", msg.Text("help.flag.profile_url", nil))
	f.BoolVar(&o.template, "template", false, msg.Text("help.flag.template", nil))
	f.BoolVarP(&a.yes, "yes", "y", false, msg.Text("help.flag.yes", nil))
	f.BoolVarP(&a.quiet, "quiet", "q", false, msg.Text("help.flag.quiet", nil))
	cmd.MarkFlagsMutuallyExclusive("profile", "template")
	return cmd
}

// runInit sets up this machine in the seven steps of spec "sqd init": dependencies,
// folders, the profile, its validation, the pinned commit, the shims and the next steps.
// Only a clone uses the network.
func (a *app) runInit(cmd *cobra.Command, o initOptions) error {
	ctx := cmd.Context()
	home, err := xdg.Home(a.getenv)
	if err != nil {
		return msg.New("state.no_home", nil)
	}
	dirs := xdg.DirsFor(home, a.getenv)
	p := a.printer()
	self, err := os.Executable()
	if err != nil {
		return msg.IOError(msg.Text("io.read", nil), "squadrn", err)
	}
	if err := a.initDependencies(dirs, self); err != nil {
		return err
	}
	for _, dir := range []string{dirs.Config, dirs.Data, dirs.State} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return msg.IOError(msg.Text("io.create", nil), dir, err)
		}
	}
	//nolint:gosec // G302 wants 0600 for files; a folder needs x to be entered
	if err := os.Chmod(dirs.Data, 0o700); err != nil { // it holds every account's sign-in
		return msg.IOError(msg.Text("io.write", nil), dirs.Data, err)
	}
	release, err := state.Lock(dirs.State, lockWait)
	if err != nil {
		return err
	}
	defer release()

	path, err := workspace.ProfilePath(dirs, home, a.getenv)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	existed, err := a.initProfile(cmd, dir, path, o)
	if err != nil {
		return err
	}
	prof, head, err := checkProfileRepo(ctx, dir, path, home)
	if err != nil {
		return err // a clone stays, so the user can fix it
	}
	configPath := filepath.Join(dirs.Config, config.FileName)
	cfg, err := config.Load(configPath, home)
	if err != nil {
		return err
	}
	keys := []config.Key{{Name: "profile_dir", Value: dir}}
	// The commit is trusted once, when init puts the profile here. A profile that was already
	// here keeps its trusted commit: commits since then are reviewed by profile pull.
	if head != "" && (!existed || cfg.TrustedCommit == "") {
		// With require_signed, the first commit trusted needs a signature too, as each one
		// profile pull brings does (ADR 0029).
		if cfg.RequireSigned {
			if _, err := gitOut(ctx, dir, "verify-commit", head); err != nil {
				return msg.New("profile.unsigned", map[string]string{"commit": head[:12], "dir": shellWord(dir)})
			}
		}
		keys = append(keys, config.Key{Name: "trusted_commit", Value: head})
	}
	if err := config.Set(configPath, keys...); err != nil {
		return err
	}
	if err := initShims(dirs, self, a.getenv("PATH")); err != nil {
		return err
	}
	if err := a.initPathLine(dirs, home); err != nil {
		return err
	}
	for _, name := range slices.Sorted(maps.Keys(prof.Accounts)) {
		p.Next("sqd account login " + name)
	}
	p.Next("sqd sync")
	return nil
}

// initDependencies stops without git and warns about a missing agent, or on Linux about
// the programs Claude Code's sandbox needs, without which it silently does not run.
func (a *app) initDependencies(dirs xdg.Dirs, self string) error {
	if _, err := lookPath("git", a.getenv("PATH")); err != nil {
		return gitMissing()
	}
	p := a.printer()
	for _, name := range []string{"claude", "codex"} {
		if _, err := shim.RealBinary(name, a.getenv("PATH"), agent.ShimDir(dirs), self); err != nil {
			c, _ := compat.For(name)
			p.WarnLine(msg.Text("init.agent_missing", map[string]string{"name": name, "install_url": c.InstallURL}))
		}
	}
	if runtime.GOOS == "linux" {
		for _, name := range []string{"bwrap", "socat"} {
			if _, err := lookPath(name, a.getenv("PATH")); err != nil {
				p.WarnLine(msg.Text("init.sandbox_missing", map[string]string{"name": name}))
			}
		}
	}
	return nil
}

// initProfile puts a profile at dir: an existing one is kept; otherwise --profile clones,
// --template writes the template, and without either init asks, which needs a terminal.
// It reports whether the profile was already there.
func (a *app) initProfile(cmd *cobra.Command, dir, path string, o initOptions) (bool, error) {
	p := a.printer()
	if _, err := os.Stat(path); err == nil {
		p.Line(msg.Text("init.profile_exists", map[string]string{"path": p.Path(path)}))
		return true, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return false, msg.IOError(msg.Text("io.read", nil), path, err)
	}
	url := o.profileURL
	if url == "" && !o.template {
		if !p.Interactive() {
			return false, usageWhy(cmd, msg.Text("usage.missing_profile_source", nil), msg.Text("usage.why_profile_source", nil))
		}
		answer, err := p.Ask(msg.Text("init.ask_url", nil))
		if err != nil {
			return false, err
		}
		url = answer
	}
	if url == "" {
		return false, writeTemplate(cmd.Context(), dir, path)
	}
	p.Line(msg.Text("init.cloning", map[string]string{"url": redactURL(url), "dir": p.Path(dir)}))
	// "--" ends the options: a URL starting with "-" is not read as one.
	return false, a.gitTerm(cmd.Context(), "", "clone", "--no-recurse-submodules", "--", url, dir)
}

// writeTemplate writes the template profile into a new Git repository with no commit yet,
// so the user's first commit is theirs.
func writeTemplate(ctx context.Context, dir, path string) error {
	backend := "pass"
	if runtime.GOOS == "darwin" {
		backend = "keychain"
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return msg.IOError(msg.Text("io.create", nil), dir, err)
	}
	if err := state.WriteAtomic(path, []byte(profile.Template(backend)), 0o644); err != nil {
		return err
	}
	_, err := gitOut(ctx, dir, "init", "--quiet")
	return err
}

// checkProfileRepo validates the profile with the files of its HEAD commit, and returns
// that commit; a repository with no commit yet has only the rules of squadrn.toml.
func checkProfileRepo(ctx context.Context, dir, path, home string) (*profile.Profile, string, error) {
	data, err := os.ReadFile(path) //nolint:gosec // the profile the user chose
	if err != nil {
		return nil, "", msg.IOError(msg.Text("io.read", nil), path, err)
	}
	head := gitHead(ctx, dir)
	var files []profile.TreeEntry
	if head != "" {
		if files, err = gitTree(ctx, dir, head); err != nil {
			return nil, "", err
		}
	}
	prof, err := profile.Parse(data, home, files)
	return prof, head, err
}

// initShims links claude and codex in the shim folder to this binary.
func initShims(dirs xdg.Dirs, self, pathEnv string) error {
	binary := shim.HookBinary(self, pathEnv)
	for _, name := range []string{"claude", "codex"} {
		if c, ok := linkChange(filepath.Join(agent.ShimDir(dirs), name), binary); ok {
			if err := c.Do(); err != nil {
				return err
			}
		}
	}
	return nil
}

// pathMarker precedes the line init adds to a shell's startup file.
const pathMarker = "# added by squadrn"

// initPathLine adds the shim folder to PATH in the startup file of the user's shell, after
// showing the line and asking, and records it in the manifest so uninstall removes it.
func (a *app) initPathLine(dirs xdg.Dirs, home string) error {
	p := a.printer()
	line := pathLine(agent.ShimDir(dirs), home)
	file := rcFile(filepath.Base(a.getenv("SHELL")), home, a.getenv("ZDOTDIR"), runtime.GOOS)
	if file == "" {
		p.Line(msg.Text("init.path_manual", nil))
		p.Line("  " + line)
		p.Line(msg.Text("init.new_shell", nil))
		return nil
	}
	data, err := os.ReadFile(file) //nolint:gosec // the user's own shell startup file
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return msg.IOError(msg.Text("io.read", nil), file, err)
	}
	if strings.Contains(string(data), line) {
		return nil
	}
	p.Line("  " + line)
	ok, err := p.Confirm(msg.Text("init.path_confirm", map[string]string{"file": p.Path(file)}), true)
	if err != nil {
		return err
	}
	if !ok {
		p.Line(msg.Text("init.path_skipped", nil))
		return nil
	}
	m, err := state.LoadManifest(dirs.State)
	if err != nil {
		return err
	}
	if _, err := state.AppendLine(m, file, pathMarker+"\n"+line+"\n"); err != nil {
		return err
	}
	if err := m.Save(); err != nil {
		return err
	}
	p.Line(msg.Text("init.path_added", map[string]string{"file": p.Path(file)}))
	p.Line(msg.Text("init.new_shell", nil))
	return nil
}

// pathLine is the export line that puts the shim folder first on PATH, written with $HOME
// when the folder is under it, as spec "sqd init" shows.
func pathLine(shimDir, home string) string {
	dir := shimDir
	if rel, err := filepath.Rel(home, shimDir); err == nil && !strings.HasPrefix(rel, "..") {
		dir = "$HOME/" + filepath.ToSlash(rel)
	}
	return "export PATH=" + strconv.Quote(dir+":$PATH")
}

// rcFile is the startup file the shell reads (spec "Tính di động"): zsh reads .zshrc, in
// ZDOTDIR when set; a login bash, as macOS opens, reads .bash_profile, and Linux .bashrc.
// Another shell is "": init prints the line for the user to add.
func rcFile(shell, home, zdotdir, goos string) string {
	switch shell {
	case "zsh":
		if zdotdir != "" {
			return filepath.Join(zdotdir, ".zshrc")
		}
		return filepath.Join(home, ".zshrc")
	case "bash":
		if goos == "darwin" {
			return filepath.Join(home, ".bash_profile")
		}
		return filepath.Join(home, ".bashrc")
	}
	return ""
}

// lookPath finds name in pathEnv, the PATH of this run.
func lookPath(name, pathEnv string) (string, error) {
	for _, dir := range filepath.SplitList(pathEnv) {
		if !filepath.IsAbs(dir) {
			continue
		}
		path := filepath.Join(dir, name)
		if fi, err := os.Stat(path); err == nil && fi.Mode().IsRegular() && fi.Mode().Perm()&0o111 != 0 {
			return path, nil
		}
	}
	return "", fs.ErrNotExist
}
