package cli

import (
	"errors"
	"io/fs"
	"os"

	"github.com/spf13/cobra"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/compat"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/secret"
	"github.com/hoangthaininh/squadrn-cli/internal/workspace"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

func (a *app) newAccountLoginCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "login <name>",
		Short:   msg.Text("help.account.login.short", nil),
		Example: msg.Text("help.account.login.examples", nil),
		Args:    accountArg,
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.runAccountLogin(cmd, args[0])
		},
	}
}

func (a *app) newAccountLogoutCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "logout <name>",
		Short:   msg.Text("help.account.logout.short", nil),
		Example: msg.Text("help.account.logout.examples", nil),
		Args:    accountArg,
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.runAccountLogout(cmd, args[0])
		},
	}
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
	acct, err := findAccount(cmd, m.Profile, name)
	if err != nil {
		return m, acct, nil, err
	}
	if m.Host, err = a.host(home, dirs); err != nil {
		return m, acct, nil, err
	}
	ad := m.Adapters()[0]
	if acct.Agent == profile.AgentCodex {
		ad = m.Adapters()[1]
	}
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
	if err := os.MkdirAll(agent.AccountDir(m.Dirs, acct), 0o700); err != nil {
		return msg.IOError(msg.Text("io.create", nil), agent.AccountDir(m.Dirs, acct), err)
	}
	t := agent.Terminal{In: a.stdin, Out: a.stdout, Err: a.stderr}
	if err := ad.Login(cmd.Context(), acct, t); err != nil {
		var secretErr *secret.Error
		if errors.As(err, &secretErr) {
			return unresolved(acct.Secret)
		}
		return agentErr(err, ad.Name())
	}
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
	}
	st, err := ad.Status(cmd.Context(), acct)
	if err != nil {
		return agentErr(err, ad.Name())
	}
	if e := agent.SignInProblem(acct, st); e != nil {
		return e
	}
	p.Line(msg.Text("login.done", map[string]string{"account": name, "method": agent.MethodName(acct.Agent, st.Method)}))
	return nil
}

// runAccountLogout runs the agent's official sign-out in the account's folder.
func (a *app) runAccountLogout(cmd *cobra.Command, name string) error {
	_, acct, ad, err := a.accountMachine(cmd, name)
	if err != nil {
		return err
	}
	t := agent.Terminal{In: a.stdin, Out: a.stdout, Err: a.stderr}
	return agentErr(ad.Logout(cmd.Context(), acct, t), ad.Name())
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

func (a *app) newAccountPurgeCmd() *cobra.Command {
	var dryRun bool
	cmd := &cobra.Command{
		Use:     "purge <name>",
		Short:   msg.Text("help.account.purge.short", nil),
		Example: msg.Text("help.account.purge.examples", nil),
		Args:    accountArg,
		RunE: func(_ *cobra.Command, args []string) error {
			return a.runAccountPurge(args[0], dryRun)
		},
	}
	f := cmd.Flags()
	f.BoolVar(&dryRun, "dry-run", false, msg.Text("help.flag.dry_run", nil))
	f.BoolVarP(&a.yes, "yes", "y", false, msg.Text("help.flag.yes", nil))
	f.BoolVarP(&a.quiet, "quiet", "q", false, msg.Text("help.flag.quiet", nil))
	return cmd
}

// runAccountPurge deletes the folder of an account the profile no longer has (spec "sqd
// account purge"). The folder holds the sign-in and the session history, so the user types
// the account's name; Enter or y is not enough.
func (a *app) runAccountPurge(name string, dryRun bool) error {
	m, err := a.machine()
	if err != nil {
		return err
	}
	if _, ok := m.Profile.Accounts[name]; ok {
		return msg.New("account.in_profile", map[string]string{"name": name})
	}
	p := a.printer()
	var dir string
	for _, ag := range []profile.Agent{profile.AgentClaude, profile.AgentCodex} {
		d := agent.AccountDir(m.Dirs, profile.Account{Name: name, Agent: ag})
		if _, err := os.Lstat(d); err == nil {
			dir = d
			break
		}
	}
	if dir == "" || !profile.ValidName(name) {
		// Nothing left to delete, as after an earlier purge: running it again is safe.
		p.Line(msg.Text("purge.nothing", map[string]string{"account": name}))
		return nil
	}
	p.Line(msg.Text("purge.logout_first", map[string]string{"account": name}))
	if dryRun {
		p.Line(msg.Text("purge.would_delete", map[string]string{"dir": p.Path(dir)}))
		p.Line(msg.Text("apply.dry_run", nil))
		return nil
	}
	ok, err := p.ConfirmTyped(msg.Text("purge.confirm", map[string]string{"account": name, "dir": p.Path(dir)}), name)
	if err != nil {
		return err
	}
	if !ok {
		p.Cancelled()
		return nil
	}
	if err := os.RemoveAll(dir); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return msg.IOError(msg.Text("io.delete", nil), dir, err)
	}
	p.Line(msg.Text("purge.done", map[string]string{"dir": p.Path(dir)}))
	return nil
}
