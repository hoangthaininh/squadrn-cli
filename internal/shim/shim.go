// Package shim is the mode the binary runs in when called as claude or codex: it picks the
// account of the workspace that owns the current directory and replaces itself with the
// agent's real binary. It never opens the network or reads the manifest; its only write is
// unpacking the core plugin of its own version and, for a session started with --settings, the
// settings merged from it (ADR 0087), and the only program it runs before the agent
// is the secret backend of an account that signs in with a token (ADR 0078).
package shim

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/term"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/agent/claude"
	"github.com/hoangthaininh/squadrn-cli/internal/compat"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/secret"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
	"github.com/hoangthaininh/squadrn-cli/internal/ui"
	"github.com/hoangthaininh/squadrn-cli/internal/workspace"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// maxDepth is how many shims may call each other before the shim stops: a loop that never
// increments would never reach it.
const maxDepth = 3

// pluginDirsVar is the variable that points Claude Code at the core plugin.
const pluginDirsVar = "CLAUDE_CODE_PLUGIN_DIRS"

// Request is one run of the shim, or of sqd run and sqd which, with everything it reads
// from the operating system, so tests replace it.
type Request struct {
	Agent                string   // "claude" or "codex"
	Args                 []string // the user's arguments after the agent's name
	Environ              []string
	Getenv               func(string) string
	Cwd                  string
	Self                 string // this executable
	StdoutTTY, StderrTTY bool
	Version              string // names the core plugin folder of this binary
	// Explicit is sqd run: SQUADRN_DISABLE and SQUADRN_SHIM_DEPTH do not apply, and a
	// directory outside every workspace stops with workspace.not_found unless Account is set.
	Explicit bool
	Account  string // sqd run --account: this account instead of the workspace's
	// Binary is the agent to run instead of the one found on PATH: the Claude Code an
	// editor extension bundles and passes to its process wrapper.
	Binary string
	// Editor marks a session an editor extension starts: it has no terminal, yet it is an
	// interactive session, so the project's settings load as in a terminal.
	Editor bool
}

// process is a Request that execs; the launcher uses the same fields.
type process struct {
	Request
	exec func(path string, argv, env []string) error
}

// Main runs the shim for the agent name with the user's args and returns an exit code; on
// success it does not return, since the process becomes the agent. version names the core
// plugin folder of this binary.
func Main(name, version string, args []string) int {
	if err := Exec(NewRequest(name, version, args)); err != nil {
		return report(err, os.Getenv)
	}
	return 0
}

// IDEName is the link in the shim folder that editors run as their Claude process wrapper.
const IDEName = "claude-ide"

// IDE runs Claude Code for an editor extension, as claudeCode.claudeProcessWrapper: the
// extension calls the wrapper with the path of its bundled Claude Code, when it has one,
// then the arguments (VS Code docs, "Extension settings"). The shim's plan for the current
// folder applies, so the session gets the workspace's account; the binary is the bundled
// one, or the claude on PATH when none was passed.
func IDE(version string, args []string) int {
	r := NewRequest("claude", version, args)
	r.Editor = true
	if len(args) > 0 && isProgram(args[0]) {
		r.Binary, r.Args = args[0], args[1:]
	}
	if err := (process{Request: r, exec: syscall.Exec}).run(); err != nil {
		return report(err, os.Getenv)
	}
	return 0
}

// isProgram reports whether arg is the absolute path of an executable file, and so the
// bundled binary rather than an argument for Claude Code.
func isProgram(arg string) bool {
	if !filepath.IsAbs(arg) {
		return false
	}
	fi, err := os.Stat(arg)
	return err == nil && fi.Mode().IsRegular() && fi.Mode().Perm()&0o111 != 0
}

// NewRequest reads the running process into a Request.
func NewRequest(name, version string, args []string) Request {
	self, _ := os.Executable()
	cwd, _ := os.Getwd()
	return Request{
		Agent: name, Args: args, Environ: os.Environ(), Getenv: os.Getenv, Cwd: cwd, Self: self,
		StdoutTTY: term.IsTerminal(int(os.Stdout.Fd())), StderrTTY: term.IsTerminal(int(os.Stderr.Fd())), Version: version,
	}
}

// Exec plans r, unpacks the core plugin when a Claude session needs it, and replaces the
// process with the agent. It returns only on failure.
func Exec(r Request) error {
	return process{Request: r, exec: syscall.Exec}.run()
}

// report prints err on stderr in the three parts of every squadrn error and returns its
// exit code. The shim prints nothing else, so it never mixes with the agent's output.
func report(err error, getenv func(string) string) int {
	ui.New(os.Stdout, os.Stderr, ui.Options{Color: "auto", Getenv: getenv}).Error(err)
	var e *msg.Error
	if errors.As(err, &e) {
		return msg.ExitCode(e.Code)
	}
	return 1
}

// Plan is what the shim decided: the binary, its arguments and its environment, and why.
type Plan struct {
	Binary       string
	Argv         []string // argv[0] is Binary
	Env          []string
	Workspace    profile.Workspace
	Account      string
	PickedBy     string             // how Account was picked, one of workspace's Picked constants
	PickScore    float64            // the used percent behind a least-used pick
	Vars         []agent.EnvVar     // the variables set or unset for the workspace
	Warning      *msg.Error         // printed before a session opens: its token has ended
	Hint         string             // the command that adds an account, when the agent runs without squadrn for want of one
	Secret       *agent.StartSecret // what run reads and adds to Env just before exec; nil for none
	Inserted     []string           // the arguments put right after the agent's name, or a server's (ADR 0061)
	SettingsFile string             // the workspace layer of Claude settings, when loaded
	Reason       string

	session bool          // the arguments open a session, or serve some
	merged  *settingsFile // the layer and the user's own --settings in one, which run writes
	kept    []string      // the user's settings that lost to a rule of the workspace
}

// Reasons of a Plan; sqd which reports the first four.
const (
	ReasonWorkspace  = "workspace"
	ReasonOutside    = "outside_workspace"
	ReasonDisabled   = "disabled"
	ReasonNotAllowed = "not_allowed"
	reasonNested     = "nested"
)

func (pr process) run() error {
	pl, err := Resolve(pr.Request)
	if err != nil {
		return err
	}
	// Every plan that points Claude Code at the core plugin needs it, also codex in a
	// workspace that allows claude (a nested claude inherits the variable) and run --account.
	if slices.ContainsFunc(pl.Vars, func(v agent.EnvVar) bool { return v.Name == pluginDirsVar }) {
		if err := Unpack(pr.dirs(), pr.Version, HookBinary(pr.Self, pr.Getenv("PATH"))); err != nil {
			return err
		}
	}
	env := pl.Env
	if pl.Secret != nil {
		if env, err = withSecret(env, *pl.Secret, pr.Getenv, secret.For); err != nil {
			return err
		}
	}
	if pl.Warning != nil {
		ui.New(os.Stdout, os.Stderr, ui.Options{Color: "auto", Getenv: pr.Getenv}).Warn(pl.Warning)
	}
	if pl.Hint != "" && pr.StdoutTTY && pr.StderrTTY && state.FirstTime(pr.dirs().State, pr.Agent) {
		text := msg.Text("shim.unmanaged", map[string]string{"agent": pr.Agent, "command": pl.Hint})
		ui.New(os.Stdout, os.Stderr, ui.Options{Color: "auto", Getenv: pr.Getenv}).Notice(text)
	}
	if pl.merged != nil {
		if err := pl.merged.write(time.Now()); err != nil {
			return err
		}
	}
	if len(pl.kept) > 0 && pr.StderrTTY {
		ui.New(os.Stdout, os.Stderr, ui.Options{Color: "auto", Getenv: pr.Getenv}).Notice(
			msg.Text("launch.rules_kept", map[string]string{"workspace": pl.Workspace.Name, "keys": strings.Join(pl.kept, ", ")}))
	}
	if err := pr.exec(pl.Binary, pl.Argv, env); err != nil {
		return msg.IOError(msg.Text("io.run", nil), pl.Binary, err)
	}
	return nil
}

func (r Request) dirs() xdg.Dirs {
	home, _ := xdg.Home(r.Getenv)
	return xdg.DirsFor(home, r.Getenv)
}

// Resolve runs the six steps of the shim up to exec. The Plan holds what is known when an
// error stops it (after workspace.agent_not_allowed, the workspace), for sqd which.
//
// Every branch removes the shim folder from PATH and sets SQUADRN_SHIM_DEPTH, even where the
// account is left alone: a version manager's own shim that looks claude up on PATH would
// otherwise reach this shim again forever (INV-8).
func Resolve(r Request) (Plan, error) {
	home, homeErr := xdg.Home(r.Getenv)
	dirs := xdg.DirsFor(home, r.Getenv)
	shimDir := ""
	if homeErr == nil {
		shimDir = agent.ShimDir(dirs)
	}
	binary, err := r.Binary, error(nil)
	if binary == "" {
		binary, err = RealBinary(r.Agent, r.Getenv("PATH"), shimDir, r.Self)
	}
	pl := Plan{Binary: binary, Argv: append([]string{binary}, r.Args...)}
	if err != nil {
		if homeErr == nil {
			err = r.notInstalled(err, dirs, home)
		}
		return pl, err
	}
	guard := func(depth int, vars []agent.EnvVar) []string {
		vars = append(vars,
			agent.Set("PATH", StripPath(r.Getenv("PATH"), shimDir)),
			agent.Set("SQUADRN_SHIM_DEPTH", strconv.Itoa(depth)))
		return agent.Apply(r.Environ, vars)
	}

	// Step 1: the user asked for the agent as it is.
	if !r.Explicit && r.Getenv("SQUADRN_DISABLE") == "1" {
		pl.Reason, pl.Env = ReasonDisabled, guard(1, nil)
		return pl, nil
	}
	// Step 2: a shim below this one already chose the account; count the hop, and give a claude in
	// its workspace the rules like any other start (ADR 0087). A folder
	// in another workspace than the inherited one starts over, as when a shell opened from a
	// session cds there (ADR 0018); the reset sets SQUADRN_WORKSPACE, so the next hop counts.
	if v := r.Getenv("SQUADRN_SHIM_DEPTH"); !r.Explicit && v != "" && !r.enteredWorkspace(homeErr, dirs, home) {
		depth, err := strconv.Atoi(v)
		if err != nil || depth < 1 {
			depth = 1
		}
		depth++
		if depth > maxDepth {
			return pl, msg.New("internal.unexpected", map[string]string{
				"summary": msg.Text("shim.recursion", map[string]string{"agent": r.Agent, "depth": strconv.Itoa(depth)}),
			})
		}
		pl.Reason = reasonNested
		var vars []agent.EnvVar
		if homeErr == nil && r.Agent == string(profile.AgentClaude) {
			if vars, err = r.inherit(&pl, dirs, home); err != nil {
				return pl, err
			}
		}
		pl.Env = guard(depth, vars)
		return pl, nil
	}
	if homeErr != nil {
		return pl, msg.New("state.no_home", nil)
	}
	// Step 4: the workspace of the current directory. A missing or broken profile stops the
	// shim: running the agent as it is would quietly use the default account.
	m, err := workspace.Load(dirs, home, r.Getenv, r.Version)
	if err != nil {
		return pl, err
	}
	if m.Adopted != "" { // its launcher is named in the environment
		m.Host.Binary = HookBinary(r.Self, r.Getenv("PATH"))
	}
	a := profile.Agent(r.Agent)
	ws, inside := m.Resolve(r.Cwd)
	if r.Account != "" {
		acct, ok := m.Profile.Accounts[r.Account]
		if !ok || acct.Agent != a {
			return pl, msg.New("usage.invalid", map[string]string{
				"detail":  msg.Text("usage.unknown_account", map[string]string{"name": r.Account}),
				"command": "run",
				"why":     msg.Text("usage.why_account", nil),
			})
		}
		if !inside {
			ws = profile.Workspace{}
		}
		ws.SetAccount(a, acct.Name)
	} else if !inside {
		if r.Explicit {
			return pl, msg.New("workspace.not_found", map[string]string{"dir": r.Cwd})
		}
		pl.Vars = m.OutsideEnv(a, r.Args, r.Getenv)
		pl.Reason, pl.Env = ReasonOutside, guard(1, slices.Clone(pl.Vars))
		pl.Hint = r.unmanaged(m, dirs)
		return pl, nil
	}
	pl.Workspace = ws
	// Step 5: the agent must be allowed there and set up on this machine.
	acct, ok := m.Account(ws, a)
	if !ok {
		pl.Reason = ReasonNotAllowed
		return pl, msg.New("workspace.agent_not_allowed", map[string]string{"agent": r.Agent, "workspace": ws.Name})
	}
	pl.Account = acct.Name
	if picked, ok := m.Picked(ws, a); ok {
		pl.PickedBy, pl.PickScore = picked.By, picked.Score
	}
	pl.Vars = m.Env(ws)
	pl.Secret = startSecret(m, acct, r.Args)
	pl.Reason = ReasonWorkspace
	// Step 6: the rules of the workspace on the command line.
	own, err := r.arguments(&pl, m, ws, acct, dirs)
	if err != nil {
		return pl, err
	}
	if pl.session && pl.Secret != nil && !r.Editor {
		if e := agent.TokenProblem(acct, time.Now()); e != nil && e.Code == "auth.token_ended" {
			pl.Warning = e
		}
	}
	env := slices.Concat(pl.Vars, own)
	if r.leavesSession(pl.Vars) {
		for _, name := range parentSessionVars {
			env = append(env, agent.Unset(name))
		}
	}
	pl.Env = guard(1, env)
	return pl, m.CheckSynced(ws, a)
}

// inherit completes the plan of a claude started inside a session. It keeps the account of that
// session, and gets the rest of what a start outside one gets. Outside every workspace, and in an
// account squadrn does not know there, nothing changes (INV-1); guard-workspace stops an account
// that is not the workspace's.
func (r Request) inherit(pl *Plan, dirs xdg.Dirs, home string) ([]agent.EnvVar, error) {
	m, err := workspace.Load(dirs, home, r.Getenv, r.Version)
	if err != nil {
		return nil, nil //nolint:nilerr // the shim before this one read the profile and chose
	}
	ws, inside := m.Resolve(r.Cwd)
	if !inside {
		return nil, nil
	}
	if m.Adopted != "" {
		m.Host.Binary = HookBinary(r.Self, r.Getenv("PATH"))
	}
	pl.Secret = missingSecret(m, r.Getenv, r.Args)
	name, known := m.Homes().Named(profile.AgentClaude, r.Getenv(agent.AccountVar(profile.AgentClaude)))
	if !known || !slices.Contains(ws.Pool(profile.AgentClaude), name) {
		return nil, nil
	}
	acct := m.Profile.Accounts[name]
	ws.SetAccount(profile.AgentClaude, name)
	pl.Workspace, pl.Account = ws, name
	pl.Vars = claude.InheritedEnv(m.Env(ws))
	own, err := r.arguments(pl, m, ws, acct, dirs)
	if err != nil {
		return nil, err
	}
	return slices.Concat(pl.Vars, own), m.CheckAccountSynced(ws, acct)
}

// parentSessionVars are what a Claude Code session exports to the commands it runs, tied to
// that session: its id, its inbox socket and the token that proves a sender is its own
// child, its Remote Control id and its effort (Claude Code docs, Environment variables). A
// session on another account or workspace must not carry them, or it could pass as the
// parent's child or post to the parent's inbox. The shim unsets them in the environment, not
// in Plan.Vars, so sqd which still reports only the workspace's own variables (ADR 0036).
var parentSessionVars = []string{
	"CLAUDECODE", "CLAUDE_CODE_CHILD_SESSION", "CLAUDE_CODE_SESSION_ID", "CLAUDE_CODE_BRIDGE_SESSION_ID",
	"CLAUDE_CODE_MESSAGING_SOCKET", "CLAUDE_CODE_MESSAGING_TOKEN", "CLAUDE_EFFORT",
}

// leavesSession reports whether vars move the agent to another workspace or Claude account
// than the environment it inherited.
func (r Request) leavesSession(vars []agent.EnvVar) bool {
	for _, v := range vars {
		if v.Name != "SQUADRN_WORKSPACE" && v.Name != "CLAUDE_CONFIG_DIR" {
			continue
		}
		value := ""
		if v.Value != nil {
			value = *v.Value
		}
		if value != r.Getenv(v.Name) {
			return true
		}
	}
	return false
}

// enteredWorkspace reports whether the current folder belongs to a workspace other than the
// inherited SQUADRN_WORKSPACE. A folder outside every workspace never resets the depth: the
// outside branch leaves SQUADRN_WORKSPACE as it was, so every hop would reset again. A profile
// that cannot be read keeps the hop nested; the first shim already checked it.
func (r Request) enteredWorkspace(homeErr error, dirs xdg.Dirs, home string) bool {
	if homeErr != nil {
		return false
	}
	m, err := workspace.Load(dirs, home, r.Getenv, r.Version)
	if err != nil {
		return false
	}
	ws, inside := m.Resolve(r.Cwd)
	return inside && ws.Name != r.Getenv("SQUADRN_WORKSPACE")
}

// servesSessions reports whether the agent's arguments start a server for sessions, as claude
// remote-control does. It refuses workspace arguments in front of its name, and without them
// its sessions would run without the workspace's rules (INV-10), so they go right after it; the
// people who drive those sessions are not at this terminal, so all settings sources stay
// (ADR 0061).
func servesSessions(name string, args []string) bool {
	a, _ := compat.For(name)
	return len(args) > 0 && a.IsServer(args[0])
}

// opensSession reports whether the agent's arguments open a session, so the workspace
// arguments may go in front of them. Compat's session subcommands do; its non-session ones
// keep their arguments as typed; so do the subcommands sync caches from each agent's --help,
// read only for a first word compat does not know. The session list comes first because a
// help lists session commands next to the others (ADR 0016).
func opensSession(name string, args []string, stateDir string) bool {
	if len(args) == 0 {
		return true
	}
	first := args[0]
	a, _ := compat.For(name)
	if a.IsSession(first) {
		return true
	}
	if a.IsNonSession(first) {
		return false
	}
	if first == "" || first[0] == '-' {
		return true
	}
	return !slices.Contains(cachedCommands(stateDir, name), first)
}
