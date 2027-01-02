package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hoangthaininh/squadrn-cli/internal/compat"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

type workspaceAddOptions struct {
	dir            string
	accounts       map[profile.Agent]string // from the flag named after each agent; "" when not given
	dryRun, commit bool
	safety         profile.Safety // written when set: init's guide starts an adopted account at basic
	guided         bool           // init's guide asked already: show the table, do not ask again
}

func (a *app) newWorkspaceAddCmd() *cobra.Command {
	var o workspaceAddOptions
	named := map[profile.Agent]*string{}
	cmd := &cobra.Command{
		Use:     "add <name>",
		Short:   msg.Text("help.workspace.add.short", nil),
		Example: msg.Text("help.workspace.add.examples", nil),
		Args:    nameArg,
		RunE: func(cmd *cobra.Command, args []string) error {
			o.accounts = map[profile.Agent]string{}
			for ag, name := range named {
				o.accounts[ag] = *name
			}
			return a.runWorkspaceAdd(cmd, args[0], o)
		},
	}
	f := cmd.Flags()
	f.StringVar(&o.dir, "dir", "", msg.Text("help.flag.dir", nil))
	for _, ag := range profile.Agents() {
		named[ag] = f.String(string(ag), "", textsOf(ag).AddFlag)
	}
	f.BoolVar(&o.dryRun, "dry-run", false, msg.Text("help.flag.dry_run", nil))
	f.BoolVar(&o.commit, "commit", false, msg.Text("help.flag.commit", nil))
	f.BoolVarP(&a.yes, "yes", "y", false, msg.Text("help.flag.yes", nil))
	f.BoolVarP(&a.quiet, "quiet", "q", false, msg.Text("help.flag.quiet", nil))
	a.jsonFlag(cmd)
	return cmd
}

// runWorkspaceAdd appends a [workspace.<name>] table to the profile (spec "Các lệnh còn
// lại"): the folder must exist and the flags must name accounts of the right agent, else a
// usage error; a name in use is workspace.exists. The profile's own rules then check the
// whole table. Toolchains come from the lockfiles in the folder and up to two levels below.
// With --commit, or when accepted on a terminal, the change becomes an approved commit
// (ADR 0037).
func (a *app) runWorkspaceAdd(cmd *cobra.Command, name string, o workspaceAddOptions) error {
	if !profile.ValidName(name) {
		return usageWhy(cmd, msg.Text("usage.invalid_name", map[string]string{"name": name}), msg.Text("usage.why_name", nil))
	}
	if o.dir == "" {
		o.dir = "." // the folder the user stands in, the usual case (ADR 0044)
	}
	home, err := xdg.Home(a.getenv)
	if err != nil {
		return msg.New("state.no_home", nil)
	}
	dir, err := absDir(xdg.Expand(o.dir, home))
	if err != nil {
		return usageWhy(cmd, msg.Text("usage.not_a_dir", map[string]string{"path": xdg.Abbreviate(o.dir, home)}), msg.Text("usage.why_dir", nil))
	}
	m, err := a.profileFolder()
	if err != nil {
		return err
	}
	if _, ok := m.Profile.Workspaces[name]; ok {
		return msg.New("workspace.exists", map[string]string{"name": name})
	}
	if !slices.ContainsFunc(profile.Agents(), func(ag profile.Agent) bool { return o.accounts[ag] != "" }) {
		// With one account there is nothing to choose (ADR 0044).
		self, _ := os.Executable()
		ag, names := workspaceAgent(m.Profile, a.installedAgents(m.Dirs, self))
		switch {
		case len(names) == 1:
			o.accounts = map[profile.Agent]string{ag: names[0]}
		case len(names) > 1 && !a.yes && a.printer().Interactive():
			// A choice, so ask it, as the flag would (ADR 0045).
			picked, err := a.askAccount(cmd, m.Profile, ag, names)
			if err != nil {
				return err
			}
			o.accounts = map[profile.Agent]string{ag: picked}
		case len(names) > 1:
			return whichAccount(cmd, m.Profile, ag, names)
		default:
			return usageWhy(cmd, msg.Text("usage.missing_workspace_agent", nil), msg.Text("usage.why_workspace_agent", nil))
		}
	}
	for _, ag := range profile.Agents() {
		if err := workspaceAccount(cmd, m.Profile, ag, o.accounts[ag]); err != nil {
			return err
		}
	}
	outer, nested := m.Profile.WorkspaceFor(dir)
	if nested && isRoot(m.Profile, outer, dir) {
		return usageWhy(cmd, msg.Text("usage.same_dir", map[string]string{"path": xdg.Abbreviate(o.dir, home), "name": outer.Name}), msg.Text("usage.why_same_dir", nil))
	}
	path, err := a.profilePath()
	if err != nil {
		return err
	}
	p := a.printer()
	table := workspaceTable(name, homeRelative(dir, home), o.accounts, o.safety, lockfileToolchains(dir))
	if err := profile.CheckAppend(path, table, a.getenv); err != nil {
		return err
	}
	repo, offer, err := a.appendCommit(cmd.Context(), o.commit && !o.dryRun)
	if err != nil {
		return err
	}
	if nested {
		p.Line(msg.Text("workspace.nested", map[string]string{"dir": p.Path(dir), "name": name, "outer": outer.Name}))
	}
	job := appendJob{kind: "workspace", name: name, path: path, table: table, dryRun: o.dryRun, asked: o.guided}
	if ok, err := a.confirmAppend(job); err != nil || !ok {
		return err
	}
	if err := a.editProfile(func() error { return profile.AppendTable(path, table, a.getenv) }); err != nil {
		return err
	}
	p.Line(msg.Text("workspace.added", map[string]string{"name": name}))
	if own := o.accounts[profile.AgentClaude]; own != "" && own == m.Adopted {
		p.Line(msg.Text("workspace.own_claude", nil))
	}
	return a.finishAppend(cmd.Context(), job, repo, o.commit, offer,
		msg.Text("profile.commit_workspace", map[string]string{"name": name}), "sqd sync")
}

// workspaceAgent is the agent a new workspace is for when nobody says, with its accounts, sorted:
// the first the profile has an account for, one installed here before the others (ADR 0081). No
// names mean a profile without accounts.
func workspaceAgent(prof *profile.Profile, installed []profile.Agent) (profile.Agent, []string) {
	for _, ag := range slices.Concat(installed, profile.Agents()) {
		if names := accountNames(prof, ag); len(names) > 0 {
			slices.Sort(names)
			return ag, names
		}
	}
	return "", nil
}

// whichAccount is the error for a choice between names that only a flag, or a person, can make.
func whichAccount(cmd *cobra.Command, prof *profile.Profile, ag profile.Agent, names []string) error {
	missing := msg.Text("usage.missing_workspace_account", map[string]string{"agent": string(ag)})
	if len(names) < len(prof.Accounts) { // an account of another agent would do too
		missing = msg.Text("usage.missing_workspace_agent", nil)
	}
	return usageWhy(cmd, missing, msg.Text("usage.why_workspace_agent_choices",
		map[string]string{"product": textsOf(ag).Short, "agent": string(ag), "accounts": strings.Join(names, ", ")}))
}

// workspaceAccount checks the account a flag of workspace add names: it exists and is an
// account of that flag's agent. An empty name is no account, which is allowed.
func workspaceAccount(cmd *cobra.Command, prof *profile.Profile, ag profile.Agent, name string) error {
	if name == "" {
		return nil
	}
	acct, ok := prof.Accounts[name]
	if !ok {
		detail := msg.Text("usage.unknown_account", map[string]string{"name": name})
		return inFlag(unknownName(cmd, detail, name, accountNames(prof, ag), msg.Text("usage.why_account", nil), "sqd account list"), "--"+string(ag))
	}
	if acct.Agent != ag {
		return usageWhy(cmd, msg.Text("usage.wrong_agent_account", map[string]string{"name": name, "agent": string(acct.Agent)}), msg.Text("usage.why_wrong_agent", nil))
	}
	return nil
}

// isRoot reports whether dir is the folder of ws itself, compared the way the profile
// compares folders (links, case on macOS): ws owns dir but not the folder above it.
func isRoot(prof *profile.Profile, ws profile.Workspace, dir string) bool {
	parent, ok := prof.WorkspaceFor(filepath.Dir(dir))
	return !ok || parent.Name != ws.Name
}

// absDir is path made absolute from the current folder; an error when it is not a folder.
func absDir(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", os.ErrInvalid
	}
	return abs, nil
}

// lockfileToolchains names the toolchains whose lockfiles are in dir or in its folders up to
// two levels below, in the order of internal/compat/toolchains.toml (spec "Cấu hình agent
// theo workspace"): a workspace often holds several repositories, and each one's gate is
// picked at run time from its nearest lockfile. Dependency and hidden folders are skipped,
// links to folders are not followed, and at most scanLimit folders are read, so a folder as
// large as a home directory stays quick; the result is a suggestion the user sees first.
func lockfileToolchains(dir string) []string {
	owner := map[string]string{} // lockfile name -> toolchain
	for _, name := range compat.ToolchainNames() {
		tc, _ := compat.ToolchainNamed(name)
		for _, lock := range tc.Lockfiles {
			owner[lock] = name
		}
	}
	found := map[string]bool{}
	level, read := []string{dir}, 0
	for depth := 0; depth <= scanDepth && len(level) > 0; depth++ {
		var next []string
		for _, d := range level {
			if read == scanLimit {
				break
			}
			read++
			entries, err := os.ReadDir(d)
			if err != nil {
				continue // an unreadable folder holds nothing we can use
			}
			for _, e := range entries {
				switch {
				case e.IsDir() && !skipScan(e.Name()):
					next = append(next, filepath.Join(d, e.Name()))
				case !e.IsDir() && owner[e.Name()] != "":
					found[owner[e.Name()]] = true
				}
			}
		}
		level = next
	}
	var names []string
	for _, name := range compat.ToolchainNames() {
		if found[name] {
			names = append(names, name)
		}
	}
	return names
}

const (
	scanDepth = 2    // levels of folders below the workspace folder
	scanLimit = 4096 // folders read at most
)

// skipScan reports whether a folder named name is left out of the lockfile scan: hidden
// folders (.git, .venv) and dependency folders hold other projects' lockfiles.
func skipScan(name string) bool {
	return strings.HasPrefix(name, ".") || name == "node_modules" || name == "vendor"
}

// workspaceTable is the TOML workspace add appends, with an agent table when the folder
// has lockfiles, and then the gate of the first toolchain commented out: the gate runs only
// a command the profile names, so the user turns it on by removing the # (ADR 0029).
func workspaceTable(name, dir string, accounts map[profile.Agent]string, safety profile.Safety, toolchains []string) string {
	keys := [][2]string{{"dir", dir}}
	for _, ag := range profile.Agents() {
		if acct := accounts[ag]; acct != "" {
			keys = append(keys, [2]string{string(ag), acct})
		}
	}
	table := tomlTable("workspace."+name, keys)
	if safety != "" {
		table += "\n[workspace." + name + ".agent]\nsafety = " + tomlString(string(safety)) + "\n"
	}
	if len(toolchains) == 0 {
		return table
	}
	quoted := make([]string, len(toolchains))
	for i, t := range toolchains {
		quoted[i] = tomlString(t)
	}
	if safety == "" {
		table += "\n[workspace." + name + ".agent]\n"
	}
	table += "toolchains = [" + strings.Join(quoted, ", ") + "]\n"
	// A check runs what Claude wrote, so none is suggested where it would run outside a sandbox (ADR 0090).
	suggest := profile.Workspace{Gate: profile.Gate{Sandbox: true}, Agent: profile.AgentConfig{Safety: safety}}.GateBoxed(runtime.GOOS)
	for _, t := range toolchains {
		if !suggest {
			break
		}
		if tc, ok := compat.ToolchainNamed(t); ok && tc.Gate != "" {
			return table + "\n# [workspace." + name + ".gate]\n# command = " + tomlString(tc.Gate) + "\n"
		}
	}
	return table
}

// homeRelative writes dir with ~ when it is under home, also when home is reached through a
// symlink and dir is already resolved, as /var and /private/var on macOS: a profile shared
// between machines needs ~ to mean each person's own home.
func homeRelative(dir, home string) string {
	if short := xdg.Abbreviate(dir, home); short != dir {
		return short
	}
	if resolved, err := filepath.EvalSymlinks(home); err == nil && resolved != home {
		return xdg.Abbreviate(dir, resolved)
	}
	return dir
}

// askAccount asks which account of agent ag a new workspace uses, until the answer is one of
// names; Enter gives up with the error the missing flag gives.
func (a *app) askAccount(cmd *cobra.Command, prof *profile.Profile, ag profile.Agent, names []string) (string, error) {
	p := a.printer()
	product, choices := textsOf(ag).Short, strings.Join(names, ", ")
	for {
		answer, err := p.Ask(msg.Text("workspace.ask_account", map[string]string{"product": product, "accounts": choices}))
		switch {
		case err != nil:
			return "", err
		case answer == "":
			return "", whichAccount(cmd, prof, ag, names)
		case slices.Contains(names, answer):
			return answer, nil
		}
		p.WarnLine(msg.Text("workspace.unknown_account", map[string]string{"name": answer, "product": product}))
	}
}
