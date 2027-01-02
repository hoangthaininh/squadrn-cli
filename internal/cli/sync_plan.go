package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/compat"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/shim"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
	"github.com/hoangthaininh/squadrn-cli/internal/workspace"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// host gathers what the adapters need from this machine (ADR 0020): the stable squadrn path
// hooks and launchers run, and a finder that skips the shims. Sync adds the instructions it
// had approved.
func (a *app) host(home string, dirs xdg.Dirs) (agent.Host, error) {
	self, err := os.Executable()
	if err != nil {
		return agent.Host{}, msg.IOError(msg.Text("io.read", nil), "squadrn", err)
	}
	pathEnv := a.getenv("PATH")
	binary := shim.HookBinary(self, pathEnv)
	if !filepath.IsAbs(binary) {
		// hooks, the launcher and the shim links would hold a path that runs nothing
		return agent.Host{}, msg.IOError(msg.Text("io.read", nil), binary, fs.ErrNotExist)
	}
	shimDir := agent.ShimDir(dirs)
	return agent.Host{
		Home:    home,
		Binary:  binary,
		Environ: os.Environ(),
		Find: func(name string) (string, error) {
			return shim.RealBinary(name, pathEnv, shimDir, self)
		},
	}, nil
}

// syncInput is everything the sync plan is made from (INV-4): the profile and paths, the
// binary version, and the subcommands each installed agent lists in --help.
type syncInput struct {
	m        workspace.Machine
	home     string
	only     string              // --workspace: limit account changes and cleanup to it
	commands map[string][]string // nil: no agent installed, the cache is left alone
}

// desired is what the machine should hold, every change a create, before Reconcile compares
// it with the disk: shim links, the core plugin and the removal of old versions, the shared
// Codex skills, each account's files, and the help cache.
func (in syncInput) desired() (state.Plan, error) {
	dirs := in.m.Dirs
	binary := in.m.Host.Binary
	var pl state.Plan
	for _, name := range append(agentNames(), shim.IDEName) {
		path := filepath.Join(agent.ShimDir(dirs), name)
		if _, err := os.Lstat(path); name == shim.IDEName && err != nil {
			continue // made by sqd ide vscode install, kept current once it exists
		}
		c, ok := shimChange(name, binary, dirs, in.home)
		if name == shim.IDEName {
			c, ok = linkChange(path, binary) // an editor says itself when its target is gone
		}
		if ok {
			pl = append(pl, c)
		}
	}
	files, err := shim.PluginFiles(binary)
	if err != nil {
		return nil, err
	}
	pl = append(pl, in.core(files)...)
	if in.usesCodex() {
		pl = append(pl, in.skills(files)...)
	}
	adapters := map[string]agent.Adapter{}
	for _, ad := range in.m.Adapters() {
		adapters[ad.Name()] = ad
	}
	for _, acct := range in.accounts() {
		for _, c := range adapters[string(acct.Agent)].Plan(acct, *in.m.Profile) {
			if in.only != "" && in.isLayer(c.Path) && !under(c.Path, in.layerDir()) {
				continue
			}
			pl = append(pl, c)
		}
	}
	if c, ok := in.cache(); ok {
		pl = append(pl, c)
	}
	if c, ok := in.anchor(); ok {
		pl = append(pl, c)
	}
	return pl, nil
}

// anchor writes <data>/dirs.json when it does not record this home and these folders, so a
// session started with another $HOME still finds them through its account (ADR 0043). Only
// squadrn writes it, so like the help cache it stays out of the manifest.
func (in syncInput) anchor() (state.Change, bool) {
	path := filepath.Join(in.m.Dirs.Data, xdg.AnchorFile)
	content := xdg.AnchorFor(in.home, in.m.Dirs).Marshal()
	current, err := os.ReadFile(path) //nolint:gosec // squadrn's own data file
	action := state.ActionCreate
	switch {
	case err == nil && bytes.Equal(current, content):
		return state.Change{}, false
	case err == nil:
		action = state.ActionModify
	}
	return state.Change{Action: action, Path: path, Do: func() error {
		return state.WriteAtomic(path, content, 0o600)
	}}, true
}

// accounts are the accounts sync writes, sorted by name: all of them, or with --workspace
// every account of the workspace's pools.
func (in syncInput) accounts() []profile.Account {
	p := in.m.Profile
	var names []string
	if in.only == "" {
		for name := range p.Accounts {
			names = append(names, name)
		}
	} else {
		ws := p.Workspaces[in.only]
		names = ws.AccountNames()
	}
	slices.Sort(names)
	accts := make([]profile.Account, 0, len(names))
	for _, name := range names {
		accts = append(accts, p.Accounts[name])
	}
	return accts
}

func (in syncInput) usesCodex() bool {
	for _, acct := range in.m.Profile.Accounts {
		if acct.Agent == profile.AgentCodex {
			return true
		}
	}
	return false
}

func (in syncInput) isLayer(path string) bool {
	return under(path, filepath.Join(in.m.Dirs.Data, "workspaces"))
}

// layerDir is the folder of the settings files of the workspace of --workspace.
func (in syncInput) layerDir() string {
	return filepath.Dir(agent.SettingsFile(in.m.Dirs, in.only))
}

// scope says which manifest entries sync may clean up: the account and workspace files it
// writes and the shared skills, never what other commands manage, such as a shell's rc file.
// With --workspace only the accounts of that workspace and its layer.
func (in syncInput) scope() func(string) bool {
	if in.only != "" {
		layers := in.layerDir()
		var accountDirs []string
		for _, acct := range in.accounts() {
			accountDirs = append(accountDirs, in.m.Homes().Own(acct))
		}
		return func(p string) bool {
			return under(p, layers) || slices.ContainsFunc(accountDirs, func(d string) bool { return under(p, d) })
		}
	}
	accounts := in.m.Homes().Root()
	skills := in.skillsDir()
	return func(p string) bool {
		return under(p, accounts) || in.isLayer(p) || strings.HasPrefix(p, filepath.Join(skills, skillPrefix))
	}
}

// order puts the plan in the order Apply runs it (spec, sync): shim links, core plugin,
// shared skills, then for the accounts the ide links, subagents, other files and
// settings.json, then workspace layers and the help cache; by path within each. A change
// cleanup made inside an account's folder is shown under that account, and a workspace
// layer under its workspace.
func (in syncInput) order(pl state.Plan) {
	dirs := in.m.Dirs
	accounts := in.m.Homes().Root()
	rank := func(c state.Change) int {
		switch {
		case under(c.Path, agent.ShimDir(dirs)):
			return 0
		case under(c.Path, filepath.Join(dirs.Data, "core")):
			return 1
		case under(c.Path, in.skillsDir()):
			return 2
		case under(c.Path, accounts):
			rel, _ := filepath.Rel(accounts, c.Path)
			parts := strings.SplitN(filepath.ToSlash(rel), "/", 3)
			switch {
			case len(parts) < 3:
				return 5
			case parts[2] == "ide":
				return 3
			case strings.HasPrefix(parts[2], "agents/"):
				return 4
			case parts[2] == "settings.json":
				return 6
			}
			return 5
		case in.isLayer(c.Path):
			return 7
		case under(c.Path, dirs.State):
			return 8
		}
		return 9
	}
	pl.SortBy(rank)
	layers := filepath.Join(dirs.Data, "workspaces")
	for i, c := range pl {
		if in.isLayer(c.Path) {
			if rel, err := filepath.Rel(layers, c.Path); err == nil {
				pl[i].Workspace = strings.SplitN(filepath.ToSlash(rel), "/", 2)[0]
			}
			continue
		}
		if c.Account != "" || !under(c.Path, accounts) {
			continue
		}
		rel, _ := filepath.Rel(accounts, c.Path)
		if parts := strings.Split(filepath.ToSlash(rel), "/"); len(parts) >= 2 {
			pl[i].Account = parts[1]
		}
	}
}

// shimChange writes the shim of an agent unless it is there, in place of a link of squadrn before 0.11.
func shimChange(name, binary string, dirs xdg.Dirs, home string) (state.Change, bool) {
	dir := agent.ShimDir(dirs)
	path, want := filepath.Join(dir, name), shim.Script(name, binary, dir, home)
	action := state.ActionCreate
	if fi, err := os.Lstat(path); err == nil {
		action = state.ActionModify
		if have, err := os.ReadFile(path); err == nil && fi.Mode().IsRegular() && fi.Mode().Perm() == shimMode && bytes.Equal(have, want) { //nolint:gosec // squadrn's own file
			return state.Change{}, false
		}
	}
	return state.Change{Action: action, Path: path, Do: func() error {
		if err := state.MkdirAll(dir, 0o700); err != nil {
			return err
		}
		return state.WriteAtomic(path, want, shimMode) // takes the place of a link, not of its target
	}}, true
}

const shimMode = 0o700

// linkChange makes path a link to target unless it already is one.
func linkChange(path, target string) (state.Change, bool) {
	current, err := os.Readlink(path)
	if err == nil && current == target {
		return state.Change{}, false
	}
	action := state.ActionCreate
	if _, err := os.Lstat(path); err == nil {
		action = state.ActionModify
	}
	return state.Change{Action: action, Path: path, Do: func() error { return state.Link(path, target) }}, true
}

// core writes this version's plugin folder when it is missing or differs from the rendered
// plugin, and removes every version older than the one before it (spec "Nâng cấp và tương
// thích"). A folder whose name is not a version is left alone, and a build without a
// version removes nothing.
func (in syncInput) core(files map[string][]byte) state.Plan {
	dirs, version := in.m.Dirs, in.m.Version
	coreDir := filepath.Join(dirs.Data, "core")
	var pl state.Plan
	versionDir := filepath.Join(coreDir, version)
	if !shim.CoreHolds(dirs, version, files) {
		action := state.ActionCreate
		if _, err := os.Lstat(versionDir); err == nil {
			action = state.ActionModify
		}
		pl = append(pl, state.Change{Action: action, Path: versionDir, Do: func() error {
			if err := shim.WriteCore(dirs, version, files); err != nil {
				return msg.IOError(msg.Text("io.write", nil), versionDir, err)
			}
			return nil
		}})
	}
	current, ok := compat.ParseVersion(version)
	if !ok {
		return pl
	}
	entries, _ := os.ReadDir(coreDir)
	var older []string
	var previous string
	var previousV compat.Version
	for _, e := range entries {
		v, ok := compat.ParseVersion(e.Name())
		if !ok || !e.IsDir() || v.Compare(current) >= 0 {
			continue
		}
		older = append(older, e.Name())
		if previous == "" || v.Compare(previousV) > 0 {
			previous, previousV = e.Name(), v
		}
	}
	for _, name := range older {
		if name == previous {
			continue
		}
		path := filepath.Join(coreDir, name)
		pl = append(pl, state.Change{Action: state.ActionDelete, Path: path, Do: func() error {
			return removeTree(path)
		}})
	}
	return pl
}

// removeTree removes an old version's folder by renaming it aside first, so a crash never
// leaves half a plugin under a version name.
func removeTree(path string) error {
	tmp, err := os.MkdirTemp(filepath.Dir(path), ".sqd-unpack-")
	if err != nil {
		return msg.IOError(msg.Text("io.delete", nil), path, err)
	}
	if err := os.Rename(path, filepath.Join(tmp, "v")); err != nil {
		_ = os.Remove(tmp)
		return msg.IOError(msg.Text("io.delete", nil), path, err)
	}
	if err := os.RemoveAll(tmp); err != nil {
		return msg.IOError(msg.Text("io.delete", nil), path, err)
	}
	return nil
}

const skillPrefix = "squadrn-"

func (in syncInput) skillsDir() string { return filepath.Join(in.home, ".agents", "skills") }

// skills copies the core plugin's skills into ~/.agents/skills/squadrn-<name>, where every
// Codex account reads personal skills (spec, Codex adapter step 5).
func (in syncInput) skills(files map[string][]byte) state.Plan {
	const prefix = "squadrn-core/skills/"
	var names []string
	for name := range files {
		if strings.HasPrefix(name, prefix) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	var pl state.Plan
	for _, name := range names {
		rel := strings.TrimPrefix(name, prefix)
		path := filepath.Join(in.skillsDir(), skillPrefix+filepath.FromSlash(rel))
		pl = append(pl, state.Change{Action: state.ActionCreate, Path: path, Content: files[name], Mode: 0o600})
	}
	return pl
}

// cache writes the help cache when it differs from what the agents list now. An agent whose
// help could not be read this time keeps the list cached before.
func (in syncInput) cache() (state.Change, bool) {
	if in.commands == nil {
		return state.Change{}, false
	}
	path := filepath.Join(in.m.Dirs.State, shim.CommandsFile)
	current, err := os.ReadFile(path) //nolint:gosec // squadrn's own state file
	merged := map[string][]string{}
	if err == nil {
		_ = json.Unmarshal(current, &merged) // a broken cache is replaced
	}
	for name, list := range in.commands {
		merged[name] = list
	}
	b, jerr := json.Marshal(merged)
	if jerr != nil {
		return state.Change{}, false
	}
	content := append(slices.Clip(b), '\n')
	action := state.ActionCreate
	switch {
	case err == nil && bytes.Equal(current, content):
		return state.Change{}, false
	case err == nil:
		action = state.ActionModify
	}
	return state.Change{Action: action, Path: path, Do: func() error {
		return state.WriteAtomic(path, content, 0o600)
	}}, true
}

// helpCommands reads the Commands section of each installed agent's --help, which opens no
// session. An agent whose help cannot be read is left out.
func helpCommands(ctx context.Context, h agent.Host, installs map[string]agent.Install) map[string][]string {
	if len(installs) == 0 {
		return nil
	}
	commands := map[string][]string{}
	for name, inst := range installs {
		out, code, err := h.Probe(ctx, inst.Path, []string{"--help"}, nil)
		if err != nil || code != 0 {
			continue
		}
		commands[name] = agent.ParseCommands(out)
	}
	if len(commands) == 0 {
		return nil
	}
	return commands
}

// under reports whether path is dir or inside it.
func under(path, dir string) bool {
	return path == dir || strings.HasPrefix(path, dir+string(filepath.Separator))
}
