package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/compat"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/shim"
	"github.com/hoangthaininh/squadrn-cli/internal/workspace"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

func (a *app) newAgentCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "agent",
		Short:   msg.Text("help.agent.short", nil),
		Example: msg.Text("help.agent.examples", nil),
		Args:    unknownCommand,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	cmd.AddCommand(a.newAgentListCmd())
	return cmd
}

func (a *app) newAgentListCmd() *cobra.Command {
	var all bool
	cmd := &cobra.Command{
		Use:     "list",
		Short:   msg.Text("help.agent.list.short", nil),
		Example: msg.Text("help.agent.list.examples", nil),
		Args:    unknownCommand,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return a.runAgentList(cmd.Context(), all)
		},
	}
	cmd.Flags().BoolVar(&all, "all", false, msg.Text("help.flag.all_agents", nil))
	a.jsonFlag(cmd)
	return cmd
}

// The states of an agent, as sqd agent list --json names them (ADR 0081).
const (
	agentReady          = "ready"
	agentNoAccount      = "no_account"
	agentTooOld         = "too_old"
	agentTooNew         = "too_new"
	agentUnknownVersion = "unknown_version"
	agentNotInstalled   = "not_installed"
)

// agentState says how one agent stands on this machine.
type agentState struct {
	name     string
	install  agent.Install
	accounts []string // of the profile, sorted
	state    string
}

func (s agentState) installed() bool { return s.state != agentNotInstalled }
func (s agentState) needed() bool    { return len(s.accounts) > 0 }

// label is the state in the table.
func (s agentState) label() string {
	switch s.state {
	case agentNoAccount:
		return msg.Text("agent.state.no_account", nil)
	case agentTooOld:
		return msg.Text("agent.state.too_old", nil)
	case agentTooNew:
		return msg.Text("agent.state.too_new", nil)
	case agentUnknownVersion:
		return msg.Text("agent.state.unknown_version", nil)
	case agentNotInstalled:
		return msg.Text("agent.state.not_installed", nil)
	}
	return msg.Text("agent.state.ready", nil)
}

// runAgentList lists the agents that are installed and those the profile has an account for, or
// with all every one squadrn knows. It works before sqd init: no profile needs no agent.
func (a *app) runAgentList(ctx context.Context, all bool) error {
	m, err := a.machineOrEmpty()
	if err != nil {
		return err
	}
	states := agentStates(ctx, m)
	p := a.printer()
	if a.json {
		list := make([]map[string]any, 0, len(states))
		for _, s := range states {
			c, _ := compat.For(s.name)
			list = append(list, map[string]any{
				"name": s.name, "installed": s.installed(), "needed": s.needed(), "version": nullable(s.install.Version),
				"binary": nullable(s.install.Path), "accounts": nonNil(s.accounts), "state": s.state, "install_url": c.InstallURL,
			})
		}
		return p.JSON(a.command, map[string]any{"agents": list}, nil)
	}
	if !all {
		states = slices.DeleteFunc(states, func(s agentState) bool { return !s.installed() && !s.needed() })
	}
	if len(states) == 0 {
		a.sayNoAgent()
		return nil
	}
	rows := make([][]string, 0, len(states))
	var next []string
	for _, s := range states {
		rows = append(rows, []string{s.name, orNone(s.install.Version, msg.Text("field.none", nil)), strconv.Itoa(len(s.accounts)), s.label()})
		if !s.needed() || s.state == agentReady {
			continue
		}
		step := "sqd doctor"
		if !s.installed() {
			step = installStep(s.name)
		}
		if !slices.Contains(next, step) {
			next = append(next, step)
		}
	}
	p.Table([]string{msg.Text("field.agent", nil), msg.Text("field.version_upper", nil), msg.Text("field.accounts_upper", nil), msg.Text("field.use_state", nil)}, rows)
	p.NextSteps(next)
	return nil
}

// machineOrEmpty is machine with a Host, or with a profile that holds nothing before there is an
// approved one.
func (a *app) machineOrEmpty() (workspace.Machine, error) {
	home, err := xdg.Home(a.getenv)
	if err != nil {
		return workspace.Machine{}, msg.New("state.no_home", nil)
	}
	m, err := a.machine()
	var e *msg.Error
	if errors.As(err, &e) && (e.Code == "profile.not_found" || e.Code == "profile.no_snapshot") {
		m, err = workspace.Machine{Profile: &profile.Profile{}, Dirs: xdg.DirsFor(home, a.getenv), Version: Version()}, nil
	}
	if err != nil {
		return m, err
	}
	m.Host, err = a.host(home, m.Dirs)
	return m, err
}

// agentStates looks at every agent squadrn knows, in its order. It runs --version of each one that
// is installed.
func agentStates(ctx context.Context, m workspace.Machine) []agentState {
	var out []agentState
	for _, ad := range m.Adapters() {
		s := agentState{name: ad.Name(), accounts: slices.Sorted(slices.Values(accountNames(m.Profile, profile.Agent(ad.Name()))))}
		inst, err := ad.Detect(ctx)
		s.install = inst
		c, _ := compat.For(s.name)
		fit := c.Fit(inst.Version)
		switch {
		case errors.Is(err, agent.ErrNotInstalled):
			s.state = agentNotInstalled
		case err != nil, fit == compat.FitUnreadable:
			s.state = agentUnknownVersion
		case fit == compat.FitOlder:
			s.state = agentTooOld
		case fit == compat.FitNewer:
			s.state = agentTooNew
		case !s.needed():
			s.state = agentNoAccount
		default:
			s.state = agentReady
		}
		out = append(out, s)
	}
	return out
}

// installedAgents are the agents whose own program is on PATH, in squadrn's order.
func (a *app) installedAgents(dirs xdg.Dirs, self string) []profile.Agent {
	var out []profile.Agent
	for _, ag := range profile.Agents() {
		if _, err := shim.RealBinary(string(ag), a.getenv("PATH"), agent.ShimDir(dirs), self); err == nil {
			out = append(out, ag)
		}
	}
	return out
}

// firstAccount is the step after a profile without accounts: one for the first agent installed, or
// sqd init, which says what to install.
func (a *app) firstAccount(dirs xdg.Dirs) string {
	self, _ := os.Executable()
	if installed := a.installedAgents(dirs, self); len(installed) > 0 {
		return "sqd account add " + string(installed[0]) + " <name>"
	}
	return "sqd init"
}

// installStep is the command that shows how to install the agent name.
func installStep(name string) string {
	c, _ := compat.For(name)
	command, _ := msg.RunParts(msg.New("dependency.missing", map[string]string{"name": name, "purpose": "", "install_url": c.InstallURL}))
	return command
}

// sayNoAgent names the agents to choose from, on a machine that has none.
func (a *app) sayNoAgent() {
	p := a.printer()
	p.Line(msg.Text("init.no_agent", nil))
	width := 0
	for _, name := range agentNames() {
		width = max(width, len(name))
	}
	for _, name := range agentNames() {
		c, _ := compat.For(name)
		p.Line(fmt.Sprintf("  %-*s  %s", width, name, c.InstallURL))
	}
}
