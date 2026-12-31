package cli

import (
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
)

func (a *app) newAccountRemoveCmd() *cobra.Command {
	var o removeOptions
	cmd := &cobra.Command{
		Use:     "remove <name>",
		Short:   msg.Text("help.account.remove.short", nil),
		Example: msg.Text("help.account.remove.examples", nil),
		Args:    profileAccountArg,
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.runAccountRemove(cmd, args[0], o)
		},
	}
	a.removeFlags(cmd, &o)
	return cmd
}

// runAccountRemove takes [account.<name>] out of the profile, and the tier table account add
// wrote for its plan when no other account has that plan and nobody edited it. An account a
// workspace names stays. Its folder and sign-in stay until account purge (ADR 0065).
func (a *app) runAccountRemove(cmd *cobra.Command, name string, o removeOptions) error {
	m, err := a.profileFolder()
	if err != nil {
		return err
	}
	acct, ok := m.Profile.Accounts[name]
	if !ok {
		detail := msg.Text("usage.unknown_account", map[string]string{"name": name})
		return unknownName(cmd, detail, name, slices.Collect(maps.Keys(m.Profile.Accounts)), msg.Text("usage.why_account", nil), "sqd account list")
	}
	var users []string
	for _, ws := range slices.Sorted(maps.Keys(m.Profile.Workspaces)) {
		if slices.Contains(m.Profile.Workspaces[ws].Pool(acct.Agent), name) {
			users = append(users, ws)
		}
	}
	if len(users) > 0 {
		return msg.New("account.in_use", map[string]string{"name": name, "workspaces": strings.Join(users, ", ")})
	}
	if m.Homes().Adopts(acct) { // else a later account of that name would take over ~/.claude
		return adopted(name)
	}
	path, err := a.profilePath()
	if err != nil {
		return err
	}
	tables := [][]string{{"account", name}}
	dropTier := false
	if acct.Agent == profile.AgentClaude && acct.Plan != "" && !planShared(m.Profile, acct) {
		data, err := os.ReadFile(path) //nolint:gosec // the profile path comes from squadrn's own config
		if err != nil {
			return msg.IOError(msg.Text("io.read", nil), path, err)
		}
		if dropTier = profile.HasDefaultTier(data, acct.Plan); dropTier {
			tables = append(tables, []string{"tier", "claude", acct.Plan})
		}
	}
	return a.remove(cmd.Context(), path, removal{
		kind: "account", name: name, tables: tables,
		expect: func(p *profile.Profile) {
			delete(p.Accounts, name)
			if dropTier {
				delete(p.Tiers.Claude, acct.Plan)
			}
		},
		done:   msg.Text("account.removed", map[string]string{"name": name}),
		note:   msg.Text("account.folder_stays", map[string]string{"name": name}),
		commit: msg.Text("profile.commit_remove_account", map[string]string{"name": name}),
	}, o)
}

// planShared reports whether another Claude account of p is on the plan of acct.
func planShared(p *profile.Profile, acct profile.Account) bool {
	for name, other := range p.Accounts {
		if name != acct.Name && other.Agent == profile.AgentClaude && other.Plan == acct.Plan {
			return true
		}
	}
	return false
}
