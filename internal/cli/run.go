package cli

import (
	"errors"
	"slices"

	"github.com/spf13/cobra"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/shim"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

func (a *app) newRunCmd() *cobra.Command {
	var account string
	cmd := &cobra.Command{
		Use:     "run <agent> [flags] [-- args...]",
		Short:   msg.Text("help.run.short", nil),
		Example: msg.Text("help.run.examples", nil),
		Args:    agentArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			name, rest := args[0], args[1:]
			if account != "" {
				if err := a.checkAccount(cmd, name, account); err != nil {
					return err
				}
			}
			r := a.request(name, rest)
			r.Explicit, r.Account = true, account
			err := shim.Exec(r)
			var e *msg.Error
			if errors.As(err, &e) && e.Code == "workspace.not_found" {
				e.Args["dir"] = xdg.Abbreviate(e.Args["dir"], a.getenv("HOME"))
			}
			return err
		},
	}
	cmd.Flags().StringVar(&account, "account", "", msg.Text("help.flag.account", nil))
	return cmd
}

// agentArgs takes an agent name, then only the arguments after "--", which go to the agent
// as typed.
func agentArgs(cmd *cobra.Command, args []string) error {
	dash := cmd.ArgsLenAtDash()
	if len(args) == 0 || dash == 0 {
		return usageWhy(cmd, msg.Text("usage.missing_agent", nil), msg.Text("usage.why_agent", nil))
	}
	if err := checkAgent(cmd, args[0]); err != nil {
		return err
	}
	if len(args) > 1 && (dash == -1 || dash > 1) {
		return usageWhy(cmd, msg.Text("usage.unexpected_argument", map[string]string{"name": args[1]}), msg.Text("usage.why_argument", nil))
	}
	return nil
}

// whichArgs takes exactly one agent name.
func whichArgs(cmd *cobra.Command, args []string) error {
	if len(args) == 0 {
		return usageWhy(cmd, msg.Text("usage.missing_agent", nil), msg.Text("usage.why_agent", nil))
	}
	if err := checkAgent(cmd, args[0]); err != nil {
		return err
	}
	if len(args) > 1 {
		return usageWhy(cmd, msg.Text("usage.unexpected_argument", map[string]string{"name": args[1]}), msg.Text("usage.why_argument", nil))
	}
	return nil
}

func checkAgent(cmd *cobra.Command, name string) error {
	if slices.Contains(profile.Agents(), profile.Agent(name)) {
		return nil
	}
	return unknownName(cmd, msg.Text("usage.unknown_agent", map[string]string{"name": name}), name,
		agentNames(), msg.Text("usage.why_agent", nil), "")
}

// checkAccount refuses an account the profile does not have, suggesting the nearest name, or
// one of the other agent.
func (a *app) checkAccount(cmd *cobra.Command, agentName, name string) error {
	m, err := a.machine()
	if err != nil {
		return err
	}
	acct, ok := m.Profile.Accounts[name]
	if !ok {
		detail := msg.Text("usage.unknown_account", map[string]string{"name": name})
		return inFlag(unknownName(cmd, detail, name, accountNames(m.Profile, profile.Agent(agentName)), msg.Text("usage.why_account", nil), "sqd account list"), "--account")
	}
	if string(acct.Agent) != agentName {
		return usageWhy(cmd, msg.Text("usage.wrong_agent_account", map[string]string{"name": name, "agent": string(acct.Agent)}), msg.Text("usage.why_account", nil))
	}
	return nil
}

func accountNames(p *profile.Profile, a profile.Agent) []string {
	var names []string
	for name, acct := range p.Accounts {
		if acct.Agent == a {
			names = append(names, name)
		}
	}
	return names
}

// nearest is the name closest to name within two edits, or "". It shares a letter with name at
// least: ab is no typo of xy.
func nearest(name string, names []string) string {
	best, bestDist := "", 3
	for _, n := range names {
		d := levenshtein(name, n)
		if d >= len([]rune(name)) {
			continue
		}
		if d < bestDist || (d == bestDist && n < best) {
			best, bestDist = n, d
		}
	}
	return best
}
