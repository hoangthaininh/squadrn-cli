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
	"github.com/hoangthaininh/squadrn-cli/internal/agent/claude"
	"github.com/hoangthaininh/squadrn-cli/internal/compat"
	"github.com/hoangthaininh/squadrn-cli/internal/config"
	"github.com/hoangthaininh/squadrn-cli/internal/doctor"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/shim"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
	"github.com/hoangthaininh/squadrn-cli/internal/ui"
	"github.com/hoangthaininh/squadrn-cli/internal/workspace"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

type initOptions struct {
	profileURL string
	template   bool
	dryRun     bool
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
	f.BoolVar(&o.dryRun, "dry-run", false, msg.Text("help.flag.dry_run", nil))
	f.BoolVarP(&a.yes, "yes", "y", false, msg.Text("help.flag.yes", nil))
	f.BoolVarP(&a.quiet, "quiet", "q", false, msg.Text("help.flag.quiet", nil))
	a.jsonFlag(cmd)
	cmd.MarkFlagsMutuallyExclusive("profile", "template")
	return cmd
}

// runInit sets up this machine in the seven steps of spec "sqd init": dependencies,
// folders, the profile, its validation, the pinned commit, the shims and the next steps.
// Only a clone uses the network.
func (a *app) runInit(cmd *cobra.Command, o initOptions) error {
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
	if _, err := lookPath("git", a.getenv("PATH")); err != nil {
		return gitMissing()
	}
	installed := a.installedAgents(dirs, self)
	path, err := workspace.ProfilePath(dirs, home, a.getenv)
	if err != nil {
		return err
	}
	// The plan is worked out before anything is written: a dry run prints it and stops, and
	// --json reports it (ADR 0042).
	plan, err := a.initPlan(dirs, home, path, self, o)
	if err != nil {
		return err
	}
	if o.dryRun {
		current, _ := profile.Load(path, home) // nil when init would bring the profile
		a.initAgents(cmd.Context(), current, installed)
		p.Plan(plan)
		p.Line(msg.Text("apply.dry_run", nil))
		if a.json {
			return p.JSON(a.command, syncJSON(plan, 0, nil, true), nil)
		}
		return nil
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
	prof, source, err := a.initLocked(cmd, dirs, home, path, self, o)
	if err != nil {
		return err
	}
	a.initAgents(cmd.Context(), prof, installed)
	dir := filepath.Dir(path)
	var next []string
	if source == sourceSeeded {
		next = append(next, "git -C "+shellWord(p.Path(dir))+" push -u origin HEAD")
	}
	// init run again on a machine already set up, as for a missing shell line: the guide
	// and the setup steps are done, so the next step is the check.
	setUp := source == sourceExisting && len(prof.Accounts) > 0 && len(prof.Workspaces) > 0
	switch {
	case setUp && a.unsynced(): // as after a "no" to the guide's last question
		next = append(next, "sqd sync")
	case setUp:
		next = append(next, "sqd doctor")
	case len(prof.Accounts) == 0 && len(installed) == 0: // an account needs an agent first (ADR 0081)
		if !a.json {
			if a.newShell {
				p.Line(msg.Text("init.new_shell", nil))
			}
			a.sayNoAgent()
			p.NextSteps(next)
			return nil
		}
		next = append(next, "sqd init")
	case len(prof.Accounts) == 0:
		next = append(next, "sqd account add "+string(installed[0])+" <name>")
	default:
		for _, name := range slices.Sorted(maps.Keys(prof.Accounts)) {
			// Without its agent there is no sign-in, and sync says when a token is missing.
			if acct := prof.Accounts[name]; slices.Contains(installed, acct.Agent) && acct.Auth != profile.AuthOAuthToken {
				next = append(next, "sqd account login "+name)
			}
		}
		next = append(next, "sqd sync")
	}
	if a.json {
		data := syncJSON(plan, len(plan), nil, false)
		data["next"] = next
		if source == sourceCloned {
			data["grants"] = a.sayGrants(nil, prof)
		}
		return p.JSON(a.command, data, nil)
	}
	if !a.yes && p.Interactive() && !setUp {
		return a.initGuide(cmd, prof, installed, next) // ADR 0044
	}
	p.NextSteps(next)
	return nil
}

// initLocked does init's writes under the state lock, which it releases before init goes
// on: the guide that follows runs sync, which takes the lock itself.
func (a *app) initLocked(cmd *cobra.Command, dirs xdg.Dirs, home, path, self string, o initOptions) (*profile.Profile, profileSource, error) {
	ctx := cmd.Context()
	release, err := state.Lock(dirs.State, lockWait)
	if err != nil {
		return nil, 0, err
	}
	defer release()

	dir := filepath.Dir(path)
	source, err := a.initProfile(cmd, dir, path, o)
	if err != nil {
		return nil, 0, err
	}
	prof, head, err := checkProfileRepo(ctx, dir, path, home)
	if err != nil {
		return nil, 0, err // a clone stays, so the user can fix it
	}
	configPath := filepath.Join(dirs.Config, config.FileName)
	cfg, err := config.Load(configPath, home)
	if err != nil {
		return nil, 0, err
	}
	keys := []config.Key{{Name: "profile_dir", Value: dir}}
	// The commit is trusted once, when init puts the profile here. A profile that was already
	// here keeps its trusted commit: commits since then are reviewed by profile pull.
	if head != "" && (source != sourceExisting || cfg.TrustedCommit == "") {
		if source == sourceCloned || source == sourceExisting { // somebody else may have written it (ADR 0089)
			if err := a.takeProfile(prof, dir); err != nil {
				return nil, 0, err
			}
		}
		// With require_signed, the first commit trusted needs a signature too, as each one
		// profile pull brings does (ADR 0029); a template commit init just made is its own.
		if cfg.RequireSigned && source != sourceTemplate && source != sourceSeeded {
			if _, err := gitOut(ctx, dir, "verify-commit", head); err != nil {
				return nil, 0, msg.New("profile.unsigned", map[string]string{"commit": head[:12], "dir": shellWord(dir)})
			}
		}
		keys = append(keys, config.Key{Name: "trusted_commit", Value: head})
	}
	if err := config.Set(configPath, keys...); err != nil {
		return nil, 0, err
	}
	if err := a.initSnapshot(ctx, dirs); err != nil {
		return nil, 0, err
	}
	if err := initShims(dirs, self, a.getenv("PATH"), home); err != nil {
		return nil, 0, err
	}
	if err := a.initPathLine(dirs, home); err != nil {
		return nil, 0, err
	}
	return prof, source, nil
}

// takeProfile says what a profile from elsewhere lets agents do, and asks on a terminal whether to
// use it. Who gave the URL with --yes, or in a script, chose it.
func (a *app) takeProfile(prof *profile.Profile, dir string) error {
	a.sayGrants(nil, prof)
	p := a.printer()
	if a.yes || !p.Interactive() {
		return nil
	}
	ok, err := p.Confirm(msg.Text("init.use_profile", nil), false)
	if err != nil || ok {
		return err
	}
	p.Line(msg.Text("init.not_used", map[string]string{"dir": p.Path(dir)}))
	p.Next("sqd init")
	return exitCode(1)
}

// initPlan is what init would write: the folders squadrn keeps, the profile (cloned or from
// the template) when there is none, the shims, and the lines it offers to add to the shell's
// startup file. A line the user declines is not added; the plan lists what is offered.
func (a *app) initPlan(dirs xdg.Dirs, home, path, self string, o initOptions) (state.Plan, error) {
	var pl state.Plan
	for _, dir := range []string{dirs.Config, dirs.Data, dirs.State} {
		if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
			pl = append(pl, state.Change{Action: state.ActionCreate, Path: dir})
		}
	}
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		target := path
		if o.profileURL != "" {
			target = filepath.Dir(path) // the clone
		}
		pl = append(pl, state.Change{Action: state.ActionCreate, Path: target})
	}
	binary := shim.HookBinary(self, a.getenv("PATH"))
	for _, name := range agentNames() {
		if c, ok := shimChange(name, binary, dirs, home); ok {
			pl = append(pl, state.Change{Action: c.Action, Path: c.Path})
		}
	}
	offers, err := a.shellOffers(dirs, home)
	if err != nil {
		return nil, err
	}
	for _, file := range offeredFiles(offers) {
		action := state.ActionModify
		if _, err := os.Stat(file); errors.Is(err, fs.ErrNotExist) {
			action = state.ActionCreate
		}
		pl = append(pl, state.Change{Action: action, Path: file})
	}
	return pl, nil
}

// initSnapshot records the profile init just trusted as the snapshot agents and hooks run
// on, so they work before the first sync (ADR 0037). A profile with a trusted commit gives
// the content of that commit, when HEAD is approved and clean; sync reports the reason
// otherwise. A profile without one is trusted once, here, as its commit would be: only when
// no snapshot exists yet, since a later edit is approved by sync.
func (a *app) initSnapshot(ctx context.Context, dirs xdg.Dirs) error {
	r, err := a.profileRepo()
	if err != nil {
		return err
	}
	if r.cfg.TrustedCommit == "" {
		if _, ok, err := state.ReadSnapshot(dirs.State, r.dir); err != nil || ok {
			return err
		}
	}
	src, err := a.approvedContent(ctx, r)
	if err != nil {
		return nil //nolint:nilerr // left for sync, which stops with the same error and its fix
	}
	return writeSnapshot(dirs.State, r.dir, src)
}

// initAgents warns about what the agents of prof lack here: one that is not installed, and what the
// sandbox of Claude Code needs. An agent nobody has and prof does not use is no problem (ADR 0081).
func (a *app) initAgents(ctx context.Context, prof *profile.Profile, installed []profile.Agent) {
	uses := func(ag profile.Agent) bool { return prof != nil && len(accountNames(prof, ag)) > 0 }
	for _, ag := range profile.Agents() {
		if uses(ag) && !slices.Contains(installed, ag) {
			c, _ := compat.For(string(ag))
			a.printer().WarnLine(msg.Text("init.agent_missing", map[string]string{"name": string(ag), "install_url": c.InstallURL}))
		}
	}
	if uses(profile.AgentClaude) || slices.Contains(installed, profile.AgentClaude) {
		a.initSandbox(ctx, prof)
	}
}

// initSandbox warns on Linux about a sandbox Claude Code could not use: its programs missing, or
// the system refusing it. It says nothing when prof turns the sandbox on nowhere (ADR 0080).
func (a *app) initSandbox(ctx context.Context, prof *profile.Profile) {
	if runtime.GOOS != "linux" || prof != nil && !prof.UsesSandbox() {
		return
	}
	p := a.printer()
	if programs, install := claude.MissingSandbox(func(name string) bool {
		_, err := lookPath(name, a.getenv("PATH"))
		return err == nil
	}); len(programs) > 0 {
		if install == "" {
			install = "xdg-open " + msg.Text("doctor.url.sandbox", nil)
		}
		p.WarnLine(msg.Text("init.sandbox_missing", map[string]string{"names": strings.Join(programs, " and "), "install": install}))
	} else {
		ctx, cancel := context.WithTimeout(ctx, doctor.DefaultTimeout)
		defer cancel()
		if blocked, help := claude.SandboxBlocked(ctx, func(name string) (string, bool) {
			path, err := lookPath(name, a.getenv("PATH"))
			return path, err == nil
		}); blocked {
			p.WarnLine(msg.Text("init.sandbox_blocked", map[string]string{"help": help}))
		}
	}
}

// profileSource is where init found or got the profile.
type profileSource int

const (
	sourceExisting profileSource = iota // already here
	sourceCloned                        // cloned from --profile
	sourceTemplate                      // written from the template
	sourceSeeded                        // an empty repository cloned, the template committed in it
)

// initProfile puts a profile at dir: an existing one is kept; otherwise --profile clones,
// --template writes the template, and without either init asks, which needs a terminal.
// An existing profile with --profile must already come from that URL: init never replaces
// it (ADR 0030). A clone without squadrn.toml is seeded with the template when the
// repository is empty, and removed otherwise.
func (a *app) initProfile(cmd *cobra.Command, dir, path string, o initOptions) (profileSource, error) {
	ctx := cmd.Context()
	p := a.printer()
	if _, err := os.Stat(path); err == nil {
		if o.profileURL != "" {
			if err := a.sameRemote(ctx, dir, o.profileURL); err != nil {
				return sourceExisting, err
			}
		}
		p.Line(msg.Text("init.profile_exists", map[string]string{"path": p.Path(path)}))
		return sourceExisting, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return sourceExisting, msg.IOError(msg.Text("io.read", nil), path, err)
	}
	url := o.profileURL
	if url == "" && !o.template {
		if !p.Interactive() {
			return sourceExisting, usageWhy(cmd, msg.Text("usage.missing_profile_source", nil), msg.Text("usage.why_profile_source", nil))
		}
		answer, err := p.Ask(msg.Text("init.ask_url", nil))
		if err != nil {
			return sourceExisting, err
		}
		url = answer
	}
	if url == "" {
		committed, err := writeTemplate(ctx, dir, path)
		if err != nil {
			return sourceTemplate, err
		}
		if committed {
			p.Line(msg.Text("init.template_created", map[string]string{"dir": p.Path(dir)}))
		} else {
			p.Line(msg.Text("init.template_uncommitted", map[string]string{"dir": p.Path(dir)}))
		}
		return sourceTemplate, nil
	}
	p.Line(msg.Text("init.cloning", map[string]string{"url": redactURL(url), "dir": p.Path(dir)}))
	_, statErr := os.Stat(dir)
	dirExisted := statErr == nil
	// "--" ends the options: a URL starting with "-" is not read as one.
	if err := a.gitTerm(ctx, "", "clone", "--no-recurse-submodules", "--", url, dir); err != nil {
		return sourceCloned, err
	}
	if _, err := os.Stat(path); err == nil {
		return sourceCloned, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return sourceCloned, msg.IOError(msg.Text("io.read", nil), path, err)
	}
	if gitHead(ctx, dir) == "" {
		// A new, empty profile repository: start it from the template, for the user to push.
		if err := writeProfileTemplate(path); err != nil {
			return sourceSeeded, err
		}
		if err := commitTemplate(ctx, dir); err != nil {
			return sourceSeeded, err
		}
		p.Line(msg.Text("init.seeded", map[string]string{"url": redactURL(url), "dir": p.Path(dir)}))
		return sourceSeeded, nil
	}
	if err := removeClone(dir, dirExisted); err != nil {
		return sourceCloned, err
	}
	return sourceCloned, msg.New("profile.no_toml", map[string]string{"url": redactURL(url)})
}

// sameRemote is nil when the profile in dir comes from url, and otherwise the error that
// says how to share it there or to clone url instead. The URLs in the hint are redacted
// like every printed URL, so one with a token needs it typed back.
func (a *app) sameRemote(ctx context.Context, dir, url string) error {
	p := a.printer()
	shown, wanted := shellWord(p.Path(dir)), shellWord(redactURL(url))
	out, err := gitOut(ctx, dir, "remote", "get-url", "--", remoteOf(ctx, dir))
	if err != nil {
		return msg.New("profile.no_remote", map[string]string{"dir": shown, "url": wanted})
	}
	have := strings.TrimSpace(out)
	if sameURL(have, url) {
		return nil
	}
	return msg.New("profile.other_remote", map[string]string{"dir": shown, "url": wanted, "remote": redactURL(have)})
}

// sameURL compares two Git URLs, ignoring a trailing slash or .git.
func sameURL(a, b string) bool {
	norm := func(s string) string {
		s = strings.TrimSuffix(strings.TrimSpace(s), "/")
		return strings.TrimSuffix(s, ".git")
	}
	return norm(a) == norm(b)
}

// removeClone takes away a clone that holds no profile, so init can run again: the whole
// folder when the clone made it, else what the clone put in it.
func removeClone(dir string, dirExisted bool) error {
	if !dirExisted {
		if err := os.RemoveAll(dir); err != nil {
			return msg.IOError(msg.Text("io.delete", nil), dir, err)
		}
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return msg.IOError(msg.Text("io.read", nil), dir, err)
	}
	for _, e := range entries {
		path := filepath.Join(dir, e.Name())
		if err := os.RemoveAll(path); err != nil {
			return msg.IOError(msg.Text("io.delete", nil), path, err)
		}
	}
	return nil
}

// writeTemplate writes the template profile into a new Git repository and commits it, so
// init pins a commit and profile status has one to compare with. When git cannot commit, as
// when it requires a signing key the profile folder has none of, the template stays
// uncommitted: a profile kept on this machine needs no commit (ADR 0054). committed says
// which.
func writeTemplate(ctx context.Context, dir, path string) (committed bool, err error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return false, msg.IOError(msg.Text("io.create", nil), dir, err)
	}
	if err := writeProfileTemplate(path); err != nil {
		return false, err
	}
	if _, err := gitOut(ctx, dir, "init", "--quiet"); err != nil {
		return false, err
	}
	return commitTemplate(ctx, dir) == nil, nil
}

func writeProfileTemplate(path string) error {
	return state.WriteAtomic(path, []byte(profile.Template(profile.SchemaURLFor(Version()))), 0o644)
}

// templateIdentity signs the template commit when git has no identity of its own: git
// would otherwise guess one from the host name, or fail. It is used for that commit only.
var templateIdentity = []string{"-c", "user.name=squadrn", "-c", "user.email=squadrn@localhost"}

// commitTemplate commits squadrn.toml as the profile's first commit, with the user's Git
// identity when one is set in git's config or environment, else templateIdentity.
func commitTemplate(ctx context.Context, dir string) error {
	if _, err := gitOut(ctx, dir, "add", "--", workspace.ProfileFile); err != nil {
		return err
	}
	var args []string
	if !gitIdentity(ctx, dir) {
		args = append(args, templateIdentity...)
	}
	args = append(args, "commit", "--quiet", "--no-verify", "-m", msg.Text("init.commit_message", nil))
	_, err := gitOut(ctx, dir, args...)
	return err
}

// gitIdentity reports whether git knows the user's name and email without guessing them.
func gitIdentity(ctx context.Context, dir string) bool {
	for _, v := range []string{"GIT_AUTHOR_IDENT", "GIT_COMMITTER_IDENT"} {
		if _, err := gitOut(ctx, dir, "-c", "user.useConfigOnly=true", "var", v); err != nil {
			return false
		}
	}
	return true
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

// initShims writes the shim of each agent for this binary.
func initShims(dirs xdg.Dirs, self, pathEnv, home string) error {
	binary := shim.HookBinary(self, pathEnv)
	for _, name := range agentNames() {
		if c, ok := shimChange(name, binary, dirs, home); ok {
			if err := c.Do(); err != nil {
				return err
			}
		}
	}
	return nil
}

// pathMarker precedes the line init adds to a shell's startup file.
const pathMarker = "# added by squadrn"

// shellOffer is one line init offers to add to the startup files of the user's shell, with the
// texts that show it: before asking, when nobody can be asked, and when the user says no.
type shellOffer struct {
	line, label, manual, skipped string
	files                        []string // those that lack it
}

// offeredFiles are the files of offers, each once.
func offeredFiles(offers []shellOffer) []string {
	var out []string
	for _, o := range offers {
		for _, f := range o.files {
			if !slices.Contains(out, f) {
				out = append(out, f)
			}
		}
	}
	return out
}

// shellOffers are the lines init offers to add to the startup files of the user's shell: the
// PATH line and the completion line, each for the files without it. A shell whose files init does
// not edit, such as fish, has no offers.
func (a *app) shellOffers(dirs xdg.Dirs, home string) ([]shellOffer, error) {
	p := a.printer()
	shell := filepath.Base(a.getenv("SHELL"))
	rc := startupFiles(shell, home, a.getenv("ZDOTDIR"), runtime.GOOS)
	if len(rc) == 0 {
		return nil, nil
	}
	text := map[string]string{}
	for _, file := range rc {
		data, err := os.ReadFile(file) //nolint:gosec // the user's own shell startup file
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, msg.IOError(msg.Text("io.read", nil), file, err)
		}
		text[file] = string(data)
	}
	line := pathLine(agent.ShimDir(dirs), home)
	var lack []string
	for i, file := range rc {
		if !strings.Contains(text[file], line) && (i == 0 || !readsRCLast(text[file])) {
			lack = append(lack, file)
		}
	}
	var offers []shellOffer
	if len(lack) > 0 {
		shown := joinFiles(p, lack)
		offers = append(offers, shellOffer{line,
			msg.Text("init.path_line", map[string]string{"file": shown}),
			msg.Text("init.path_manual_file", map[string]string{"file": shown}),
			msg.Text("init.path_skipped", nil), lack})
	}
	// A completion line the user wrote, as the getting-started guide shows, counts too.
	if c := completionLine(shell); c != "" && !strings.Contains(text[rc[0]], "sqd completion") {
		shown := p.Path(rc[0])
		offers = append(offers, shellOffer{c,
			msg.Text("init.completion_line", map[string]string{"file": shown}),
			msg.Text("init.completion_manual_file", map[string]string{"file": shown}),
			msg.Text("init.completion_skipped", nil), rc[:1]})
	}
	return offers, nil
}

// joinFiles names one file, or two with "and".
func joinFiles(p *ui.Printer, files []string) string {
	if len(files) == 2 {
		return msg.Text("init.files", map[string]string{"first": p.Path(files[0]), "second": p.Path(files[1])})
	}
	return p.Path(files[0])
}

// initPathLine adds the shim folder to PATH, and the Tab completion of sqd (ADR 0041), in
// the startup file of the user's shell. Each line is shown and asked for, marked, and
// recorded in the manifest so uninstall removes it; a line already there is not offered
// again, so running init once more adds only what is missing.
func (a *app) initPathLine(dirs xdg.Dirs, home string) error {
	p := a.printer()
	line := pathLine(agent.ShimDir(dirs), home)
	shell := filepath.Base(a.getenv("SHELL"))
	if len(startupFiles(shell, home, a.getenv("ZDOTDIR"), runtime.GOOS)) == 0 {
		// fish is not edited, but its lines and file are known; another shell gets the sh line.
		if shell == "fish" {
			p.Line(msg.Text("init.path_manual_file", map[string]string{"file": p.Path(fishConfig(home, a.getenv("XDG_CONFIG_HOME")))}))
			p.Line("  " + fishPathLine(agent.ShimDir(dirs), home))
			p.Line(msg.Text("init.completion_fish", nil))
			p.Line("  " + fishCompletionCommand(home, a.getenv("XDG_CONFIG_HOME")))
		} else {
			p.Line(msg.Text("init.path_manual", nil))
			p.Line("  " + line)
		}
		p.Line(msg.Text("init.new_shell", nil))
		return nil
	}
	offers, err := a.shellOffers(dirs, home)
	if err != nil {
		return err
	}
	if len(offers) == 0 {
		return nil
	}
	if !a.yes && !p.Interactive() {
		// Nobody to ask: the rest of init is done, so leave the lines to the user.
		for _, o := range offers {
			p.Line(o.manual)
			p.Line("  " + o.line)
		}
		p.Line(msg.Text("init.new_shell", nil))
		return nil
	}
	var m *state.Manifest
	for _, o := range offers {
		p.Line(o.label)
		p.Line("  " + o.line)
		shown := joinFiles(p, o.files)
		ok, err := p.Confirm(msg.Text("init.path_confirm", map[string]string{"file": shown}), true)
		if err != nil {
			return err
		}
		if !ok {
			p.Line(o.skipped)
			continue
		}
		if m == nil {
			if m, err = state.LoadManifest(dirs.State); err != nil {
				return err
			}
		}
		for _, file := range o.files {
			if _, err := state.AppendLine(m, file, pathMarker+"\n"+o.line+"\n"); err != nil {
				return err
			}
		}
		p.Line(msg.Text("init.path_added", map[string]string{"file": shown}))
	}
	if !a.yes && !a.json {
		a.newShell = true // init's guide follows: say it last, beside the first command
		return nil
	}
	p.Line(msg.Text("init.new_shell", nil))
	return nil
}

// completionLine loads the Tab completion of sqd in a zsh or bash startup file, or is "" for
// another shell. It does nothing when sqd is not on PATH or the shell's completion system
// is not loaded (compinit in zsh, the bash-completion package in bash), so a shell without
// them starts without an error.
func completionLine(shell string) string {
	switch shell {
	case "zsh":
		return `command -v sqd >/dev/null && (( $+functions[compdef] )) && eval "$(sqd completion zsh)"`
	case "bash":
		return `command -v sqd >/dev/null && declare -F _get_comp_words_by_ref >/dev/null && eval "$(sqd completion bash)"`
	}
	return ""
}

// fishCompletionCommand writes the fish completion of sqd where fish loads it on demand.
func fishCompletionCommand(home, configHome string) string {
	dir := filepath.Join(filepath.Dir(fishConfig(home, configHome)), "completions")
	return "sqd completion fish > " + strconv.Quote(homePath(filepath.Join(dir, "sqd.fish"), home))
}

// completionOn reports the startup file of the user's shell and whether it loads the Tab
// completion of sqd; file is "" for a shell init does not edit, which sqd doctor skips.
func (a *app) completionOn() (file string, on bool) {
	home, err := xdg.Home(a.getenv)
	if err != nil {
		return "", false
	}
	shell := filepath.Base(a.getenv("SHELL"))
	c := completionLine(shell)
	files := startupFiles(shell, home, a.getenv("ZDOTDIR"), runtime.GOOS)
	if c == "" || len(files) == 0 {
		return "", false
	}
	file = files[0]
	data, err := os.ReadFile(file) //nolint:gosec // the user's own shell startup file
	return file, err == nil && strings.Contains(string(data), "sqd completion")
}

// pathLine is the export line that puts the shim folder first on PATH, written with $HOME
// when the folder is under it, as spec "sqd init" shows.
func pathLine(shimDir, home string) string {
	return "export PATH=" + strconv.Quote(homePath(shimDir, home)+":$PATH")
}

// homePath writes path with $HOME when it is under home, for a startup file.
func homePath(path, home string) string {
	if rel, err := filepath.Rel(home, path); err == nil && !strings.HasPrefix(rel, "..") {
		return "$HOME/" + filepath.ToSlash(rel)
	}
	return path
}

// fishPathLine is the line of fish's config that puts the shim folder first on PATH.
func fishPathLine(shimDir, home string) string {
	return "fish_add_path " + strconv.Quote(homePath(shimDir, home))
}

// fishConfig is the startup file of fish: config.fish in its folder under XDG_CONFIG_HOME.
func fishConfig(home, configHome string) string {
	if !filepath.IsAbs(configHome) {
		configHome = filepath.Join(home, ".config")
	}
	return filepath.Join(configHome, "fish", "config.fish")
}

// startupFiles are the files the shell reads that the PATH line goes into, the one of an interactive
// shell first (spec "Tính di động"). zsh reads .zshrc, in ZDOTDIR when set, in every interactive shell.
// bash reads .bashrc, but a login bash, as in tmux, over SSH and in each macOS terminal, reads its login
// file instead (ADR 0091). Another shell has none: init prints the line for the user to add.
func startupFiles(shell, home, zdotdir, goos string) []string {
	switch shell {
	case "zsh":
		if zdotdir != "" {
			return []string{filepath.Join(zdotdir, ".zshrc")}
		}
		return []string{filepath.Join(home, ".zshrc")}
	case "bash":
		if goos == "darwin" {
			return []string{bashLogin(home, ".bash_profile")}
		}
		return []string{filepath.Join(home, ".bashrc"), bashLogin(home, ".profile")}
	}
	return nil
}

// bashLogin is the file a login bash reads: the first of three that is there, or the one to make. A new
// .bash_profile beside a .profile would keep bash from reading that.
func bashLogin(home, otherwise string) string {
	for _, name := range []string{".bash_profile", ".bash_login", ".profile"} {
		if path := filepath.Join(home, name); fileExists(path) {
			return path
		}
	}
	return filepath.Join(home, otherwise)
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// readsRCLast reports whether a login file reads .bashrc and leaves PATH alone after that, as Fedora's
// does: then the line in .bashrc is enough. The .profile of Ubuntu puts ~/.local/bin first after it.
func readsRCLast(text string) bool {
	reads := false
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "#"):
		case strings.Contains(line, "bashrc"):
			reads = true
		case strings.Contains(line, "PATH"):
			reads = false
		}
	}
	return reads
}

// loginShellOff is the login file of a bash user that does not put the shims on PATH, or "".
func (a *app) loginShellOff() string {
	home, err := xdg.Home(a.getenv)
	if err != nil || filepath.Base(a.getenv("SHELL")) != "bash" {
		return ""
	}
	files := startupFiles("bash", home, "", runtime.GOOS)
	login := files[len(files)-1]
	data, err := os.ReadFile(login) //nolint:gosec // the user's own shell startup file
	shims, relErr := filepath.Rel(home, agent.ShimDir(xdg.DirsFor(home, a.getenv)))
	if err != nil && !errors.Is(err, fs.ErrNotExist) || relErr != nil {
		return ""
	}
	if strings.Contains(string(data), shims) || len(files) > 1 && readsRCLast(string(data)) {
		return "" // the line of init, or one of the user's own
	}
	return login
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
