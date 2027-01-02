package cli

import (
	"context"
	"errors"
	"io/fs"
	"os"

	"github.com/spf13/cobra"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/compat"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/secret"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
	"github.com/hoangthaininh/squadrn-cli/internal/ui"
	ratelimit "github.com/hoangthaininh/squadrn-cli/internal/usage"
	"github.com/hoangthaininh/squadrn-cli/internal/workspace"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

func (a *app) newAccountLoginCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "login <name>",
		Short:   msg.Text("help.account.login.short", nil),
		Example: msg.Text("help.account.login.examples", nil),
		Args:    profileAccountArg,
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.runAccountLogin(cmd, args[0])
		},
	}
}

func (a *app) newAccountLogoutCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "logout <name>",
		Short:   msg.Text("help.account.logout.short", nil),
		Example: msg.Text("help.account.logout.examples", nil),
		Args:    profileAccountArg,
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.runAccountLogout(cmd, args[0])
		},
	}
	cmd.Flags().BoolVarP(&a.yes, "yes", "y", false, msg.Text("help.flag.yes", nil))
	return cmd
}

// accountMachine loads the machine with a Host, for the commands that run an agent, and
// returns the named account with its adapter.
func (a *app) accountMachine(cmd *cobra.Command, name string) (workspace.Machine, profile.Account, agent.Adapter, error) {
	home, err := xdg.Home(a.getenv)
	if err != nil {
		return workspace.Machine{}, profile.Account{}, nil, msg.New("state.no_home", nil)
	}
	dirs := xdg.DirsFor(home, a.getenv)
	m, err := workspace.Load(dirs, home, a.getenv, Version())
	if err != nil {
		return m, profile.Account{}, nil, err
	}
	acct, err := a.findAccount(cmd, m.Profile, name)
	if err != nil {
		return m, acct, nil, err
	}
	if m.Host, err = a.host(home, dirs); err != nil {
		return m, acct, nil, err
	}
	ad := m.Adapter(acct.Agent)
	return m, acct, ad, nil
}

// runAccountLogin runs the agent's official sign-in for the account, connected straight to
// the terminal; squadrn reads none of it and opens no credentials file (ADR-0005). Then it
// asks the agent how the account is signed in and compares that with the profile.
func (a *app) runAccountLogin(cmd *cobra.Command, name string) error {
	m, acct, ad, err := a.accountMachine(cmd, name)
	if err != nil {
		return err
	}
	if !m.Homes().Adopts(acct) { // ~/.claude is Claude Code's to make
		if err := os.MkdirAll(m.Homes().Dir(acct), 0o700); err != nil {
			return msg.IOError(msg.Text("io.create", nil), m.Homes().Dir(acct), err)
		}
	}
	t := agent.Terminal{In: a.stdin, Out: a.stdout, Err: a.stderr}
	if err := ad.Login(cmd.Context(), acct, t); err != nil {
		var secretErr *secret.Error
		if errors.As(err, &secretErr) {
			if acct.Auth == profile.AuthOAuthToken {
				if there, err := secret.Present(cmd.Context(), acct.Secret, a.getenv, m.Host.Home); err == nil && !there {
					return agent.TokenMissing(name, acct.Secret)
				}
			}
			return unresolved(acct.Secret)
		}
		var e *msg.Error
		if errors.As(err, &e) {
			return e
		}
		return agentErr(err, ad.Name())
	}
	_ = ratelimit.NewStore(m.Dirs.State).ClearRefused(name) // a cache: the next turn says whether it works
	p := a.printer()
	switch {
	case acct.Auth == profile.AuthWIF:
		if acct.Agent == profile.AgentCodex {
			p.Line(msg.Text("login.wif_codex", nil))
		}
		return nil
	case acct.Auth == profile.AuthAPIKey && acct.Agent == profile.AgentClaude:
		// No sign-in to check: sync gives Claude Code the key through apiKeyHelper.
		p.Line(msg.Text("login.key_resolves", map[string]string{"account": name, "ref": string(acct.Secret)}))
		return nil
	case acct.Auth == profile.AuthOAuthToken:
		// Nothing to sign in: the token comes from claude setup-token, which only its owner runs.
		p.Line(msg.Text("login.token_resolves", map[string]string{"account": name, "ref": string(acct.Secret)}))
		p.Line(msg.Text("login.token_renew", map[string]string{"account": name}))
		return nil
	}
	st, err := ad.Status(cmd.Context(), acct)
	if err != nil {
		return probeErr(err, ad.Name())
	}
	if e := agent.SignInProblem(acct, st); e != nil {
		return e
	}
	if st.Hidden {
		p.Line(msg.Text("doctor.status.hidden", map[string]string{"account": name}))
		return nil
	}
	p.Line(msg.Text("login.done", map[string]string{"account": name, "method": agent.SignInName(acct.Agent, st)}))
	return nil
}

// runAccountLogout runs the agent's official sign-out in the account's folder. For the user's own
// ~/.claude that signs Claude Code out everywhere on the machine, so it asks (ADR 0079).
func (a *app) runAccountLogout(cmd *cobra.Command, name string) error {
	m, acct, ad, err := a.accountMachine(cmd, name)
	if err != nil {
		return err
	}
	if m.Homes().Adopts(acct) {
		ok, err := a.printer().Confirm(msg.Text("logout.adopted", map[string]string{"account": name}), false)
		if err != nil {
			return err
		}
		if !ok {
			return ui.ErrDeclined
		}
	}
	t := agent.Terminal{In: a.stdin, Out: a.stdout, Err: a.stderr}
	if err := agentErr(ad.Logout(cmd.Context(), acct, t), ad.Name()); err != nil {
		return err
	}
	a.printer().Line(msg.Text("logout.done", map[string]string{"account": name}))
	return nil
}

// agentErr turns what running an agent returned into what the user sees: a missing binary
// is dependency.missing (exit 4); a failed command already printed its own error on the
// terminal, so squadrn exits with its status and adds nothing.
func agentErr(err error, name string) error {
	var exit *agent.ExitError
	switch {
	case err == nil:
		return nil
	case errors.Is(err, agent.ErrNotInstalled):
		c, _ := compat.For(name)
		return msg.New("dependency.missing", map[string]string{"name": name, "purpose": msg.Text("shim.purpose", nil), "install_url": c.InstallURL})
	case errors.As(err, &exit):
		return exitCode(exit.Code)
	}
	return msg.IOError(msg.Text("io.run", nil), name, err)
}

// probeErr is agentErr for a command that only reads from the agent, such as its version or
// how it is signed in: one that could not start is agent.exec_failed, since nothing changed.
func probeErr(err error, name string) error {
	var exit *agent.ExitError
	if err == nil || errors.Is(err, agent.ErrNotInstalled) || errors.As(err, &exit) {
		return agentErr(err, name)
	}
	return execFailed(name, err)
}

// execFailed is agent.exec_failed for an agent that a read-only probe could not run, with
// the system's own reason, such as "exec format error".
func execFailed(name string, err error) error {
	var e *msg.Error
	if errors.As(err, &e) {
		return err
	}
	reason := err.Error()
	if errors.As(msg.IOError(msg.Text("io.run", nil), name, err), &e) && e.Args["reason"] != "" {
		reason = e.Args["reason"]
	}
	return msg.New("agent.exec_failed", map[string]string{"agent": name, "reason": reason})
}

func (a *app) newAccountPurgeCmd() *cobra.Command {
	var dryRun bool
	cmd := &cobra.Command{
		Use:     "purge <name>",
		Short:   msg.Text("help.account.purge.short", nil),
		Example: msg.Text("help.account.purge.examples", nil),
		Args:    accountArg,
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.runAccountPurge(cmd.Context(), args[0], dryRun)
		},
	}
	f := cmd.Flags()
	f.BoolVar(&dryRun, "dry-run", false, msg.Text("help.flag.dry_run", nil))
	f.BoolVarP(&a.yes, "yes", "y", false, msg.Text("help.flag.yes", nil))
	f.BoolVarP(&a.quiet, "quiet", "q", false, msg.Text("help.flag.quiet", nil))
	a.jsonFlag(cmd)
	return cmd
}

func hasAccount(p *profile.Profile, name string) bool {
	_, ok := p.Accounts[name]
	return ok
}

// purgeResult prints the JSON result of account purge: the folders it found, and whether it
// deleted them (ADR 0042).
func (a *app) purgeResult(name string, folders []string, deleted, dryRun bool) error {
	if !a.json {
		return nil
	}
	return a.printer().JSON(a.command, map[string]any{
		"account": name, "folders": nonNil(folders), "deleted": deleted, "dry_run": dryRun,
	}, nil)
}

// runAccountPurge deletes the folder of an account the profile no longer has (spec "sqd
// account purge"), under the state lock like every command that writes. The folder holds
// the sign-in and the session history, so the user types the account's name; Enter or y is
// not enough. A name with both a Claude and a Codex folder loses both, which the plan says.
// The background sessions of a Claude account stop first, as self uninstall does, so none
// keeps running from a deleted folder.
func (a *app) runAccountPurge(ctx context.Context, name string, dryRun bool) error {
	m, err := a.machine()
	if err != nil {
		return err
	}
	if name == m.Adopted || name == m.StaleAdoption { // whatever folder it finds, never by accident
		return adopted(name)
	}
	// Both copies count: the approved one, which sessions run on, and the profile folder, where
	// account add put an account sync has not applied yet.
	_, inUse := m.Profile.Accounts[name]
	folder, err := a.profileFolder()
	switch {
	case err != nil:
		if inUse {
			return msg.New("account.in_profile", map[string]string{"name": name})
		}
	case hasAccount(folder.Profile, name):
		return msg.New("account.in_profile", map[string]string{"name": name})
	case inUse:
		return msg.New("account.removal_pending", map[string]string{"name": name})
	}
	p := a.printer()
	var found []profile.Account
	if profile.ValidName(name) {
		for _, ag := range profile.Agents() {
			acct := profile.Account{Name: name, Agent: ag}
			if _, err := os.Lstat(m.Homes().Own(acct)); err == nil {
				found = append(found, acct)
			}
		}
	}
	if len(found) == 0 {
		// Nothing left to delete, as after an earlier purge: running it again is safe.
		p.Line(msg.Text("purge.nothing", map[string]string{"account": name}))
		return a.purgeResult(name, nil, false, dryRun)
	}
	if !dryRun {
		release, err := state.Lock(m.Dirs.State, lockWait)
		if err != nil {
			return err
		}
		defer release()
	}
	if len(found) > 1 {
		p.WarnLine(msg.Text("purge.both", map[string]string{"account": name}))
	}
	var shown, folders []string
	for _, acct := range found {
		dir := m.Homes().Own(acct)
		shown = append(shown, p.Path(dir))
		folders = append(folders, dir)
		if a.maySignIn(ctx, &m, acct) {
			p.Line(msg.Text("purge.logout_first", map[string]string{"account": name}))
			p.Line("  " + logoutCommand(p, acct.Agent, dir))
		}
	}
	if dryRun {
		for _, dir := range shown {
			p.Line(msg.Text("purge.would_delete", map[string]string{"dir": dir}))
		}
		p.Line(msg.Text("apply.dry_run", nil))
		return a.purgeResult(name, folders, false, true)
	}
	ok, err := p.ConfirmTyped(msg.Text("purge.confirm", map[string]string{"account": name, "dir": joinAnd(shown)}), name)
	if err != nil {
		return err
	}
	if !ok {
		return ui.ErrDeclined
	}
	for _, acct := range found {
		dir := m.Homes().Own(acct)
		if acct.Agent == profile.AgentClaude {
			a.stopSupervisors(ctx, p, []string{dir}, m.Dirs)
		}
		if err := os.RemoveAll(dir); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return msg.IOError(msg.Text("io.delete", nil), dir, err)
		}
		p.Line(msg.Text("purge.done", map[string]string{"dir": p.Path(dir)}))
	}
	return a.purgeResult(name, folders, true, false)
}

// logoutCommand is the agent's own sign-out for the account folder dir, run past the shim:
// the account is gone from the profile, so sqd account logout cannot reach it.
func logoutCommand(p *ui.Printer, ag profile.Agent, dir string) string {
	shown := p.Path(dir)
	if shellWord(shown) != shown {
		shown = shellWord(dir) // a quoted ~ would not expand
	}
	if ag == profile.AgentCodex {
		return msg.Text("purge.logout.codex", map[string]string{"dir": shown})
	}
	return msg.Text("purge.logout.claude", map[string]string{"dir": shown})
}

// maySignIn reports whether the folder of acct may still hold a sign-in, so that purge
// says how to sign it out first: on macOS Claude Code keeps it in the Keychain, which
// deleting the folder leaves behind. Only an answer of the agent that it is signed out
// skips the hint; a missing agent, an error or no answer in time keeps it.
func (a *app) maySignIn(ctx context.Context, m *workspace.Machine, acct profile.Account) bool {
	if m.Host.Find == nil {
		home, err := xdg.Home(a.getenv)
		if err != nil {
			return true
		}
		if m.Host, err = a.host(home, m.Dirs); err != nil {
			return true
		}
	}
	ad := m.Adapter(acct.Agent)
	ctx, cancel := context.WithTimeout(ctx, doctorTimeout)
	defer cancel()
	st, err := ad.Status(ctx, acct)
	return err != nil || st.LoggedIn || st.Hidden
}
