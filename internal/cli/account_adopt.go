package cli

import (
	"context"
	"maps"
	"runtime"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/workspace"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

type adoptOptions struct{ undo, dryRun bool }

func (a *app) newAccountAdoptCmd() *cobra.Command {
	var o adoptOptions
	cmd := &cobra.Command{
		Use:     "adopt <name>",
		Short:   msg.Text("help.account.adopt.short", nil),
		Example: msg.Text("help.account.adopt.examples", nil),
		Args:    profileAccountArg,
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.runAccountAdopt(cmd, args[0], o)
		},
	}
	f := cmd.Flags()
	f.BoolVar(&o.undo, "undo", false, msg.Text("help.flag.undo", nil))
	f.BoolVar(&o.dryRun, "dry-run", false, msg.Text("help.flag.dry_run", nil))
	f.BoolVarP(&a.yes, "yes", "y", false, msg.Text("help.flag.yes", nil))
	f.BoolVarP(&a.quiet, "quiet", "q", false, msg.Text("help.flag.quiet", nil))
	a.jsonFlag(cmd)
	return cmd
}

// runAccountAdopt makes a Claude account the user's own ~/.claude, or with --undo gives it a
// folder of its own again (ADR 0079). Sync does the work: it writes the settings files the change
// needs, then config.toml, which is what makes it count.
func (a *app) runAccountAdopt(cmd *cobra.Command, name string, o adoptOptions) error {
	m, err := a.machine()
	if err != nil {
		return err
	}
	p := a.printer()
	if o.undo {
		if name != m.Adopted && name != m.StaleAdoption {
			p.Line(msg.Text("adopt.none", map[string]string{"account": name}))
			return a.adoptUnchanged(m.Adopted, o.dryRun)
		}
		p.Line(msg.Text("adopt.undo", map[string]string{"account": name}))
		none := ""
		return a.runSync(cmd, syncOptions{dryRun: o.dryRun, adopt: &none})
	}
	acct, err := a.findAccount(cmd, m.Profile, name)
	if err != nil {
		return err
	}
	if name == m.Adopted {
		p.Line(msg.Text("adopt.already", map[string]string{"account": name}))
		return a.adoptUnchanged(name, o.dryRun)
	}
	if err := a.adoptProblem(cmd.Context(), m, acct); err != nil {
		return err
	}
	p.Line(msg.Text("adopt.about", map[string]string{"account": name}))
	p.Line(msg.Text("adopt.writes_nothing", nil))
	if used := claudeWorkspaces(m.Profile, name); len(used) > 0 {
		p.Line(msg.Text("adopt.instructions", map[string]string{"workspaces": strings.Join(used, ", ")}))
	}
	return a.runSync(cmd, syncOptions{dryRun: o.dryRun, adopt: &name})
}

// adoptUnchanged is the JSON result of account adopt when there is nothing to do.
func (a *app) adoptUnchanged(adopted string, dryRun bool) error {
	if !a.json {
		return nil
	}
	data := syncJSON(nil, 0, nil, dryRun)
	data["adopted"] = nullable(adopted)
	return a.printer().JSON(a.command, data, nil)
}

// claudeWorkspaces are the workspaces whose Claude pool has the account name, sorted.
func claudeWorkspaces(p *profile.Profile, name string) []string {
	var out []string
	for _, ws := range slices.Sorted(maps.Keys(p.Workspaces)) {
		if slices.Contains(p.Workspaces[ws].Pool(profile.AgentClaude), name) {
			out = append(out, ws)
		}
	}
	return out
}

// adoptProblem is why acct cannot be the user's own ~/.claude on this machine, or nil. It only
// asks: the folder has to hold a claude.ai sign-in that the real claude finds with
// CLAUDE_CONFIG_DIR unset, as every session of the account will run.
func (a *app) adoptProblem(ctx context.Context, m workspace.Machine, acct profile.Account) error {
	cannot := func(reason, command string) error {
		return msg.New("account.cannot_adopt", map[string]string{"name": acct.Name, "reason": reason, "command": command})
	}
	const signIn = "SQUADRN_DISABLE=1 claude auth login" // past the shim, so into ~/.claude from any folder
	switch {
	case runtime.GOOS != "linux":
		return cannot(msg.Text("adopt.reason.macos", nil), "sqd account login "+acct.Name)
	case !workspace.Adoptable(acct):
		return cannot(msg.Text("adopt.reason.kind", nil), "sqd account list")
	case m.Adopted != "" && m.Adopted != acct.Name:
		return cannot(msg.Text("adopt.reason.other", map[string]string{"other": m.Adopted}), "sqd account adopt "+m.Adopted+" --undo")
	case a.getenv("CLAUDE_CONFIG_DIR") != "":
		return cannot(msg.Text("adopt.reason.env", nil), "unset CLAUDE_CONFIG_DIR")
	}
	home, err := xdg.Home(a.getenv)
	if err != nil {
		return msg.New("state.no_home", nil)
	}
	if m.Host, err = a.host(home, m.Dirs); err != nil {
		return err
	}
	m.Adopted = acct.Name
	ad := m.Adapter(profile.AgentClaude)
	ctx, cancel := context.WithTimeout(ctx, doctorTimeout)
	defer cancel()
	inst, err := ad.Detect(ctx)
	if err != nil {
		return probeErr(err, ad.Name())
	}
	if e := versionProblem(ad.Name(), inst.Version); e != nil {
		return e
	}
	st, err := ad.Status(ctx, acct)
	switch {
	case err != nil:
		return probeErr(err, ad.Name())
	case st.Hidden:
		return cannot(msg.Text("adopt.reason.hidden", nil), "sqd account adopt "+acct.Name)
	case !st.LoggedIn || st.Source != "claude.ai":
		return cannot(msg.Text("adopt.reason.signed_out", nil), signIn)
	case acct.Identity != "" && !strings.EqualFold(st.Email, acct.Identity):
		return cannot(msg.Text("adopt.reason.identity", map[string]string{
			"actual": orNone(st.Email, msg.Text("field.none", nil)), "expected": acct.Identity,
		}), signIn)
	}
	return nil
}

// adopted is the error of a command that would delete or replace what is in an account's folder,
// when that is the user's own ~/.claude.
func adopted(name string) error {
	return msg.New("account.adopted", map[string]string{"name": name})
}
