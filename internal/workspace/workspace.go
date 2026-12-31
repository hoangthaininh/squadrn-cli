// Package workspace answers what the shim needs for a directory: the workspace that owns
// it, the account of each agent there, and the environment and arguments to run it with.
package workspace

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/agent/claude"
	"github.com/hoangthaininh/squadrn-cli/internal/agent/codex"
	"github.com/hoangthaininh/squadrn-cli/internal/config"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
	"github.com/hoangthaininh/squadrn-cli/internal/usage"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// ProfileFile is the name of the profile inside the profile directory.
const ProfileFile = "squadrn.toml"

// ProfilePath locates squadrn.toml: SQUADRN_PROFILE_DIR when absolute (after ~), then
// profile_dir in config.toml, then the profile folder in squadrn's config directory.
func ProfilePath(dirs xdg.Dirs, home string, getenv func(string) string) (string, error) {
	if dir := xdg.Expand(getenv("SQUADRN_PROFILE_DIR"), home); filepath.IsAbs(dir) {
		return filepath.Join(filepath.Clean(dir), ProfileFile), nil
	}
	cfg, err := config.Load(filepath.Join(dirs.Config, config.FileName), home)
	if err != nil {
		return "", err
	}
	return profileIn(cfg, dirs), nil
}

func profileIn(cfg config.Config, dirs xdg.Dirs) string {
	if cfg.ProfileDir != "" {
		return filepath.Join(cfg.ProfileDir, ProfileFile)
	}
	return filepath.Join(dirs.Config, "profile", ProfileFile)
}

// locate is ProfilePath with the settings of this machine, which every loaded Machine needs: one
// whose config.toml cannot be read must not take an adopted account for one with a folder.
func locate(dirs xdg.Dirs, home string, getenv func(string) string) (string, config.Config, error) {
	cfg, err := config.Load(filepath.Join(dirs.Config, config.FileName), home)
	if err != nil {
		return "", cfg, err
	}
	if dir := xdg.Expand(getenv("SQUADRN_PROFILE_DIR"), home); filepath.IsAbs(dir) {
		return filepath.Join(filepath.Clean(dir), ProfileFile), cfg, nil
	}
	return profileIn(cfg, dirs), cfg, nil
}

// SessionHomes is Homes for what a session runs with no need of the profile: hooks and the status
// line. A config.toml that cannot be read adopts nothing.
func SessionHomes(dirs xdg.Dirs, home string) agent.Homes {
	cfg, _ := config.Load(filepath.Join(dirs.Config, config.FileName), home)
	return agent.Homes{Dirs: dirs, Home: home, Adopted: cfg.AdoptClaude}
}

// Machine is a loaded profile on one machine, for one squadrn version.
type Machine struct {
	Profile *profile.Profile
	Dirs    xdg.Dirs
	Version string     // names the core plugin folder
	Host    agent.Host // what Detect, Plan, Login and Status need; the shim has only Home
	// Selection is the account sqd use picked per workspace and agent on this machine.
	Selection state.Selection
	// Readings and Now are what pick = "least-used" ranks a pool by, read once at load so
	// every decision of one run agrees (ADR 0046); empty when no workspace uses the key.
	Readings map[string]usage.Reading
	Now      time.Time
	// Adopted is the Claude account that is the user's own ~/.claude on this machine; empty for
	// none. StaleAdoption is the one config.toml names when the profile has no such account.
	Adopted, StaleAdoption string
}

// Adopt sets which account is the user's own ~/.claude to name, from config.toml. It counts only
// while the profile has a Claude account of that name that signs in to a subscription, since no
// other sign-in is kept there.
func (m Machine) Adopt(name string) Machine {
	m.Adopted, m.StaleAdoption = "", ""
	switch acct, ok := m.Profile.Accounts[name]; {
	case name == "":
	case ok && Adoptable(acct):
		m.Adopted = name
	default:
		m.StaleAdoption = name
	}
	return m
}

// Adoptable reports whether acct may be the user's own ~/.claude.
func Adoptable(acct profile.Account) bool {
	return acct.Agent == profile.AgentClaude && acct.Auth == profile.AuthSubscription
}

// Homes says where this machine keeps the files of each account.
func (m Machine) Homes() agent.Homes {
	return agent.Homes{Dirs: m.Dirs, Home: m.Host.Home, Adopted: m.Adopted}
}

// Adapters returns every agent's adapter, in the order of profile.Agents. It stands in for the spec's
// agent.All, which agent cannot provide without importing its own subpackages (ADR 0020).
func (m Machine) Adapters() []agent.Adapter {
	all := make([]agent.Adapter, 0, len(profile.Agents()))
	for _, a := range profile.Agents() {
		all = append(all, m.Adapter(a))
	}
	return all
}

// Adapter returns the adapter of agent a, one of profile.Agents; a loaded profile names no
// other. A test checks that each of them has one here.
func (m Machine) Adapter(a profile.Agent) agent.Adapter {
	switch a {
	case profile.AgentClaude:
		return claude.New(m.Homes(), m.Version, m.Host)
	case profile.AgentCodex:
		return codex.New(m.Homes(), m.Profile.Tiers.Codex, m.Host)
	}
	return nil
}

// Resolve returns the workspace that owns dir: the longest matching prefix (INV-2). A dir in
// a git worktree kept outside every workspace, as tools that run agents in parallel do,
// resolves by the repository the worktree belongs to.
func (m Machine) Resolve(dir string) (profile.Workspace, bool) {
	if ws, ok := m.Profile.WorkspaceFor(dir); ok {
		return ws, true
	}
	if repo, ok := MainRepo(dir); ok {
		return m.Profile.WorkspaceFor(repo)
	}
	return profile.Workspace{}, false
}

// Account returns the account of agent a in ws; false when ws does not allow a. It is the
// one place that decides, through Picked: the account picked with sqd use while it is still
// in the workspace's pool, else by the workspace's pick key, the pool's default unless it is
// "least-used" (ADR 0039, ADR 0046).
func (m Machine) Account(ws profile.Workspace, a profile.Agent) (profile.Account, bool) {
	p, ok := m.Picked(ws, a)
	if !ok {
		return profile.Account{}, false
	}
	acct, ok := m.Profile.Accounts[p.Account]
	return acct, ok
}

// Uses reports whether the profile has an account for agent a.
func (m Machine) Uses(a profile.Agent) bool {
	for _, acct := range m.Profile.Accounts {
		if acct.Agent == a {
			return true
		}
	}
	return false
}

// Selected returns the account picked with sqd use for a in ws, and whether it is still in
// the pool; a picked account no longer in it is returned with false and takes no effect.
func (m Machine) Selected(ws profile.Workspace, a profile.Agent) (string, bool) {
	if ws.Name == "" {
		return "", false
	}
	picked := m.Selection[ws.Name][string(a)]
	if picked == "" {
		return "", false
	}
	return picked, slices.Contains(ws.Pool(a), picked)
}

// Env is every variable the shim sets for ws, for each agent the workspace allows: a
// nested agent (Claude Code running codex) no longer passes through the shim, since its
// folder is gone from PATH, and must still find its own account. A ws with no name, as for
// sqd run --account outside a workspace, unsets SQUADRN_WORKSPACE. The variables an agent
// the workspace does not allow would get are unset, so an account of another workspace,
// inherited from a parent session, does not reach a nested agent (ADR 0029).
func (m Machine) Env(ws profile.Workspace) []agent.EnvVar {
	var vars []agent.EnvVar
	if ws.Name != "" {
		vars = append(vars, agent.Set("SQUADRN_WORKSPACE", ws.Name))
	} else {
		vars = append(vars, agent.Unset("SQUADRN_WORKSPACE"))
	}
	for _, a := range profile.Agents() {
		if acct, ok := m.Account(ws, a); ok {
			vars = append(vars, m.Adapter(a).Env(acct, ws)...)
			continue
		}
		for _, v := range m.Adapter(a).Env(profile.Account{Agent: a}, ws) {
			if v.Value != nil {
				vars = append(vars, agent.Unset(v.Name))
			}
		}
	}
	return vars
}

// OutsideEnv is what agent a gets, run with args, in a folder outside every workspace: nothing
// (INV-1), but for the agent view on a machine with an adopted account (ADR 0079).
func (m Machine) OutsideEnv(a profile.Agent, args []string, getenv func(string) string) []agent.EnvVar {
	if a != profile.AgentClaude {
		return nil
	}
	return claude.New(m.Homes(), m.Version, m.Host).OutsideEnv(args, getenv)
}

// LaunchArgs are the arguments put right after the agent's name when a command opens a
// session. A ws with no name has no workspace layer of settings.
func (m Machine) LaunchArgs(ws profile.Workspace, a profile.Agent) []string {
	acct, ok := m.Account(ws, a)
	if !ok {
		return nil
	}
	args := m.Adapter(a).LaunchArgs(acct, ws)
	if file := m.SettingsFile(ws, acct); ws.Name == "" && file != "" {
		args = append(args, "--settings", file)
	}
	return args
}

// SettingsFile is the file a session of acct in ws gets with --settings: the workspace layer; for
// a ws with no name the full safety rules, when the account's own settings lack some of
// them (ADR 0080); "" for none.
func (m Machine) SettingsFile(ws profile.Workspace, acct profile.Account) string {
	switch {
	case acct.Agent != profile.AgentClaude:
		return ""
	case ws.Name != "":
		return m.Homes().Layer(acct, ws.Name)
	case m.Homes().Adopts(acct), m.Profile.AccountSafety(acct.Name).Below(profile.SafetyFull):
		return m.Homes().Outside(acct)
	}
	return ""
}

// CheckSynced reports workspace.not_synced when a file the agent needs in ws is missing on
// this machine: the account directory, and for Claude the workspace layer of settings,
// without which a session would run without the workspace's rules (INV-10).
func (m Machine) CheckSynced(ws profile.Workspace, a profile.Agent) error {
	acct, ok := m.Account(ws, a)
	if !ok {
		return nil
	}
	return m.CheckAccountSynced(ws, acct)
}

// CheckAccountSynced is CheckSynced for one account of ws's pools, picked or not.
func (m Machine) CheckAccountSynced(ws profile.Workspace, acct profile.Account) error {
	var paths []string
	if !m.Homes().Adopts(acct) { // ~/.claude is the user's, and Claude Code makes it
		paths = append(paths, m.Homes().Dir(acct))
	}
	if file := m.SettingsFile(ws, acct); file != "" {
		paths = append(paths, file)
	}
	for _, path := range paths {
		_, err := os.Stat(path)
		if errors.Is(err, fs.ErrNotExist) && ws.Name == "" { // sqd run --account outside a workspace
			return msg.New("account.not_synced", map[string]string{"name": acct.Name})
		}
		if errors.Is(err, fs.ErrNotExist) {
			return msg.New("workspace.not_synced", map[string]string{"workspace": ws.Name, "path": path})
		}
		if err != nil {
			return msg.IOError(msg.Text("io.read", nil), path, err)
		}
	}
	return nil
}

// Load reads the profile this machine runs on: the approved snapshot sync wrote, never the
// profile folder as it is, so a change nobody approved (a plain git pull, an edit) takes no
// effect (ADR 0037). Without a snapshot it stops with profile.no_snapshot, or with
// profile.not_found when there is no profile at all; the shim, the launcher and the hooks
// then fail closed as for a broken profile (ADR 0015).
func Load(dirs xdg.Dirs, home string, getenv func(string) string, version string) (Machine, error) {
	path, cfg, err := locate(dirs, home, getenv)
	if err != nil {
		return Machine{}, err
	}
	p, err := profile.Load(state.SnapshotPath(dirs.State, filepath.Dir(path)), home)
	var missing *msg.Error
	if errors.As(err, &missing) && missing.Code == "profile.not_found" {
		if _, statErr := os.Stat(path); errors.Is(statErr, fs.ErrNotExist) {
			return Machine{}, msg.New("profile.not_found", map[string]string{"path": path})
		}
		return Machine{}, msg.New("profile.no_snapshot", nil)
	}
	if err != nil {
		return Machine{}, err
	}
	return withSelection(Machine{Profile: p, Dirs: dirs, Version: version, Host: agent.Host{Home: home}}.Adopt(cfg.AdoptClaude))
}

// withSelection reads the accounts picked with sqd use on this machine into m.
func withSelection(m Machine) (Machine, error) {
	sel, err := state.ReadSelection(m.Dirs.State)
	if err != nil {
		return Machine{}, err
	}
	m.Selection = sel
	return withReadings(m), nil
}

// LoadFolder reads squadrn.toml in the profile folder as it is, approved or not: for the
// commands that change it or show it, never for what runs an agent or a hook.
func LoadFolder(dirs xdg.Dirs, home string, getenv func(string) string, version string) (Machine, error) {
	path, cfg, err := locate(dirs, home, getenv)
	if err != nil {
		return Machine{}, err
	}
	p, err := profile.Load(path, home)
	if err != nil {
		return Machine{}, err
	}
	return withSelection(Machine{Profile: p, Dirs: dirs, Version: version, Host: agent.Host{Home: home}}.Adopt(cfg.AdoptClaude))
}
