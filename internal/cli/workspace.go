package cli

import (
	"maps"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/workspace"
)

func (a *app) newWorkspaceCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "workspace",
		Short:   msg.Text("help.workspace.short", nil),
		Example: msg.Text("help.workspace.examples", nil),
		Args:    unknownCommand,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	cmd.AddCommand(a.newWorkspaceListCmd(), a.newWorkspaceShowCmd(), a.newWorkspaceAddCmd(), a.newWorkspaceRemoveCmd())
	return cmd
}

func (a *app) newWorkspaceListCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "list",
		Short:   msg.Text("help.workspace.list.short", nil),
		Example: msg.Text("help.workspace.list.examples", nil),
		Args:    unknownCommand,
		RunE: func(*cobra.Command, []string) error {
			return a.runWorkspaceList()
		},
	}
	a.jsonFlag(cmd)
	return cmd
}

func (a *app) runWorkspaceList() error {
	m, err := a.machine()
	if err != nil {
		return err
	}
	p := a.printer()
	names := slices.Sorted(maps.Keys(m.Profile.Workspaces))
	if a.json {
		list := make([]map[string]any, 0, len(names))
		for _, name := range names {
			ws := m.Profile.Workspaces[name]
			entry := map[string]any{"name": ws.Name, "dir": ws.Dir}
			addPools(entry, m, ws)
			list = append(list, entry)
		}
		return p.JSON(a.command, map[string]any{"workspaces": list}, nil)
	}
	none := msg.Text("field.none", nil)
	rows := make([][]string, 0, len(names))
	for _, name := range names {
		ws := m.Profile.Workspaces[name]
		row := []string{ws.Name, p.Path(ws.Dir)}
		for _, ag := range profile.Agents() {
			row = append(row, orNone(poolText(m, ws, ag), none))
		}
		rows = append(rows, row)
	}
	header := []string{msg.Text("field.name", nil), msg.Text("field.dir", nil)}
	for _, ag := range profile.Agents() {
		header = append(header, textsOf(ag).Column)
	}
	p.Table(header, rows)
	return nil
}

func (a *app) newWorkspaceShowCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "show <name>",
		Short:   msg.Text("help.workspace.show.short", nil),
		Example: msg.Text("help.workspace.show.examples", nil),
		Args:    workspaceArg,
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.runWorkspaceShow(cmd, args[0])
		},
	}
	a.jsonFlag(cmd)
	return cmd
}

// nameArg takes exactly one workspace name.
func nameArg(cmd *cobra.Command, args []string) error {
	return oneArg(cmd, args, msg.Text("usage.missing_workspace", nil), msg.Text("usage.why_workspace", nil))
}

// workspaceArg takes the name of a workspace of the profile; a missing one shows the usage
// line and points at the list of workspaces.
func workspaceArg(cmd *cobra.Command, args []string) error {
	return listedArg(cmd, args, msg.Text("usage.missing_workspace", nil), "sqd workspace list")
}

// profileAccountArg takes the name of an account of the profile; a missing one shows the
// usage line and points at the list of accounts.
func profileAccountArg(cmd *cobra.Command, args []string) error {
	return listedArg(cmd, args, msg.Text("usage.missing_account", nil), "sqd account list")
}

// listedArg takes exactly one argument, one of the names list prints: without it, the error
// shows the usage line, as clap does, and runs list instead of the help (ADR 0042).
func listedArg(cmd *cobra.Command, args []string, missing, list string) error {
	if len(args) == 0 {
		return msg.New("usage.invalid", map[string]string{
			"detail":  missing,
			"command": commandPath(cmd),
			"why":     msg.Text("usage.usage_line", map[string]string{"line": cmd.UseLine()}),
			"fix":     list,
		})
	}
	return oneArg(cmd, args, missing, "")
}

// accountArg takes exactly one account name.
func accountArg(cmd *cobra.Command, args []string) error {
	return oneArg(cmd, args, msg.Text("usage.missing_account", nil), msg.Text("usage.why_account", nil))
}

// oneArg takes exactly one argument; missing and why describe what is missing.
func oneArg(cmd *cobra.Command, args []string, missing, why string) error {
	if len(args) == 0 {
		return usageWhy(cmd, missing, why)
	}
	if len(args) > 1 {
		return usageWhy(cmd, msg.Text("usage.unexpected_argument", map[string]string{"name": args[1]}), msg.Text("usage.why_argument", nil))
	}
	return nil
}

// runWorkspaceShow shows one workspace of the profile.
func (a *app) runWorkspaceShow(cmd *cobra.Command, name string) error {
	m, err := a.machine()
	if err != nil {
		return err
	}
	ws, ok := m.Profile.Workspaces[name]
	if !ok {
		return a.unknownWorkspace(cmd, m.Profile, name)
	}
	settings := ""
	if ws.Default(profile.AgentClaude) != "" {
		settings = agent.SettingsFile(m.Dirs, ws.Name)
		if acct, ok := m.Account(ws, profile.AgentClaude); ok {
			settings = m.SettingsFile(ws, acct)
		}
	}
	p := a.printer()
	if a.json {
		data := workspaceJSON(ws, settings)
		addPools(data, m, ws)
		return p.JSON(a.command, map[string]any{"workspace": data}, nil)
	}
	p.Table(showRows(m, ws, settings, p.Path, msg.Text("field.none", nil)))
	return nil
}

func workspaceJSON(ws profile.Workspace, settings string) map[string]any {
	c := ws.Agent
	return map[string]any{
		"name": ws.Name, "dir": ws.Dir,
		"policy": ws.Policy, "client": nullable(ws.Client),
		"agent": map[string]any{
			"toolchains": nonNil(c.Toolchains), "tier": nullable(string(c.Tier)), "model": nullable(c.Model),
			"effort": nullable(c.Effort), "advisor": nullable(c.Advisor),
			"safety": string(ws.SafetyLevel()),
			"allow":  nonNil(c.Allow), "domains": nonNil(c.Domains),
		},
		"settings_file": nullable(settings),
	}
}

func showRows(m workspace.Machine, ws profile.Workspace, settings string, path func(string) string, none string) ([]string, [][]string) {
	c := ws.Agent
	row := func(label, value string) []string { return []string{label, orNone(value, none)} }
	rows := [][]string{row(msg.Text("field.row.dir", nil), path(ws.Dir))}
	for _, ag := range profile.Agents() {
		rows = append(rows, row(textsOf(ag).Row, poolText(m, ws, ag)))
	}
	return row(msg.Text("field.workspace", nil), ws.Name), append(rows,
		row(msg.Text("field.policy", nil), ws.Policy),
		row(msg.Text("field.client", nil), ws.Client),
		row(msg.Text("field.toolchains", nil), strings.Join(c.Toolchains, ", ")),
		row(msg.Text("field.tier", nil), string(c.Tier)),
		row(msg.Text("field.model", nil), c.Model),
		row(msg.Text("field.effort", nil), c.Effort),
		row(msg.Text("field.advisor", nil), c.Advisor),
		row(msg.Text("field.safety", nil), string(ws.SafetyLevel())),
		row(msg.Text("field.allow", nil), strings.Join(c.Allow, ", ")),
		row(msg.Text("field.domains", nil), strings.Join(c.Domains, ", ")),
		row(msg.Text("field.settings", nil), path(settings)),
	)
}

// addPools adds to the JSON of ws each agent's pool and the account in use on this machine,
// which sqd use may have picked from the pool (ADR 0039). The key named after an agent holds
// the default, null when the workspace does not allow the agent.
func addPools(entry map[string]any, m workspace.Machine, ws profile.Workspace) {
	pools, inUse := map[string]any{}, map[string]any{}
	for _, ag := range profile.Agents() {
		entry[string(ag)] = nullable(ws.Default(ag))
		pools[string(ag)] = nonNil(ws.Pool(ag))
		inUse[string(ag)] = nil
		if acct, ok := m.Account(ws, ag); ok {
			inUse[string(ag)] = acct.Name
		}
	}
	entry["pools"], entry["in_use"] = pools, inUse
}

// poolText is the pool of ag in ws, the default first; with more than one account, the one
// in use on this machine is marked in words, as sqd use says it, which a screen reader reads.
func poolText(m workspace.Machine, ws profile.Workspace, ag profile.Agent) string {
	pool := ws.Pool(ag)
	if len(pool) < 2 {
		return strings.Join(pool, ", ")
	}
	acct, _ := m.Account(ws, ag)
	names := make([]string, len(pool))
	for i, name := range pool {
		names[i] = name
		if name == acct.Name {
			names[i] = msg.Text("use.marked", map[string]string{"name": name})
		}
	}
	return strings.Join(names, ", ")
}

// nullable is nil for an empty value, so JSON shows null for what is not set.
func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}
