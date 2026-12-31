package doctor

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os/exec"
	"slices"
	"strings"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/agent/claude"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/secret"
	"github.com/hoangthaininh/squadrn-cli/internal/workspace"
)

// probes holds what the parallel probes found; each goroutine fills only its own fields.
type probes struct {
	git      result[string]
	approval result[*msg.Error]
	installs map[profile.Agent]*result[agent.Install]
	accounts map[string]*accountProbe
	sandbox  string // the docs page about a Linux sandbox that cannot start; "" when it can
}

type result[T any] struct {
	value T
	err   error
}

// accountProbe is what one account's probes found.
type accountProbe struct {
	status   result[agent.AuthStatus]
	plugin   result[pluginState]
	launcher result[launcherState]
	secret   result[bool]
	stored   result[bool] // an oauth-token account's folder also holds a login
}

type pluginState struct{ loaded, known bool }

// launcherState is the account's processWrapper and, when it runs this squadrn, the exit
// status of a trial run without arguments, which the launcher answers without starting
// anything.
type launcherState struct {
	wrapper string
	argv    []string
	ours    bool
	exit    int
}

// pluginLister is the part of the Claude adapter doctor uses beyond the Adapter interface.
type pluginLister interface {
	PluginLoaded(ctx context.Context, a profile.Account, id string) (loaded, known bool, err error)
}

// loginFinder is another such part, for accounts that sign in with a token.
type loginFinder interface {
	StoredLogin(ctx context.Context, a profile.Account) (bool, error)
}

// probe starts every probe that runs a program; the caller waits for them.
func (r *runner) probe() *probes {
	p := &probes{installs: map[profile.Agent]*result[agent.Install]{}, accounts: map[string]*accountProbe{}}
	if r.d.Approval != nil {
		r.spawn(func(ctx context.Context) {
			p.approval.value = r.d.Approval(ctx)
			p.approval.err = ctx.Err()
		})
	}
	r.spawn(func(ctx context.Context) {
		path, ok := lookPath("git", r.d.Getenv("PATH"))
		if !ok {
			p.git.err = exec.ErrNotFound
			return
		}
		out, err := output(ctx, []string{path, "--version"}, nil)
		p.git.value, p.git.err = strings.TrimPrefix(strings.TrimSpace(firstLine(out)), "git version "), err
	})
	m := r.d.Machine
	if m == nil {
		return p
	}
	for _, ad := range m.Adapters() {
		if !slices.Contains(Agents(m), profile.Agent(ad.Name())) {
			continue
		}
		res := &result[agent.Install]{}
		p.installs[profile.Agent(ad.Name())] = res
		r.spawn(func(ctx context.Context) { res.value, res.err = ad.Detect(ctx) })
	}
	if r.d.GOOS == "linux" && slices.Contains(Agents(m), profile.AgentClaude) && m.Profile.UsesSandbox() {
		r.spawn(func(ctx context.Context) {
			_, p.sandbox = claude.SandboxBlocked(ctx, func(name string) (string, bool) { return lookPath(name, r.d.Getenv("PATH")) })
		})
	}
	for _, name := range r.accountsInScope() {
		acct := m.Profile.Accounts[name]
		ap := &accountProbe{}
		p.accounts[name] = ap
		ad := m.Adapter(acct.Agent)
		if acct.Auth != profile.AuthWIF {
			r.spawn(func(ctx context.Context) { ap.status.value, ap.status.err = ad.Status(ctx, acct) })
		}
		if acct.Agent == profile.AgentClaude {
			if pl, ok := ad.(pluginLister); ok {
				r.spawn(func(ctx context.Context) {
					var st pluginState
					st.loaded, st.known, ap.plugin.err = pl.PluginLoaded(ctx, acct, claude.CorePlugin)
					ap.plugin.value = st
				})
			}
			r.spawn(func(ctx context.Context) { ap.launcher.value, ap.launcher.err = r.launcher(ctx, acct) })
		}
		if f, ok := ad.(loginFinder); ok && acct.Auth == profile.AuthOAuthToken {
			r.spawn(func(ctx context.Context) { ap.stored.value, ap.stored.err = f.StoredLogin(ctx, acct) })
		}
		if acct.Auth.NeedsSecret() && acct.Secret != "" {
			r.spawn(func(ctx context.Context) {
				ap.secret.value, ap.secret.err = secret.Present(ctx, acct.Secret, r.d.Getenv, r.d.Home)
			})
		}
	}
	return p
}

// accountsInScope lists, by name, the accounts of the workspaces checked whose files are
// on this machine; a workspace that is not synced gets that failure and no probes.
func (r *runner) accountsInScope() []string {
	m := r.d.Machine
	seen := map[string]bool{}
	for _, ws := range r.workspacesInScope() {
		for _, a := range profile.Agents() {
			for _, acct := range poolAccounts(m, ws, a) {
				if m.CheckAccountSynced(ws, acct) == nil {
					seen[acct.Name] = true
				}
			}
		}
	}
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// poolAccounts is every account ws may use for a, the one in use first.
func poolAccounts(m *workspace.Machine, ws profile.Workspace, a profile.Agent) []profile.Account {
	acct, ok := m.Account(ws, a)
	if !ok {
		return nil
	}
	out := []profile.Account{acct}
	for _, name := range ws.Pool(a) {
		if other, ok := m.Profile.Accounts[name]; ok && name != acct.Name {
			out = append(out, other)
		}
	}
	return out
}

// workspacesInScope lists the workspaces to check, by name.
func (r *runner) workspacesInScope() []profile.Workspace {
	m := r.d.Machine
	var out []profile.Workspace
	for _, name := range sortedKeys(m.Profile.Workspaces) {
		if r.d.Only == "" || r.d.Only == name {
			out = append(out, m.Profile.Workspaces[name])
		}
	}
	return out
}

// launcher reads the account's processWrapper and, when it runs this squadrn with
// "internal launch", runs it once without arguments.
func (r *runner) launcher(ctx context.Context, acct profile.Account) (launcherState, error) {
	var st launcherState
	if r.d.Machine.Homes().Adopts(acct) { // named in the environment, not in the user's settings
		st.argv = []string{r.d.Machine.Host.Binary, "internal", "launch"}
		st.wrapper = strings.Join(st.argv, " ")
	} else {
		settings, err := readAccountSettings(r.d.Machine.Homes().Dir(acct))
		if err != nil {
			return st, err
		}
		st.wrapper, _ = settings["processWrapper"].(string)
		st.argv = wrapperArgs(st.wrapper)
	}
	st.ours = len(st.argv) == 3 && sameFile(st.argv[0], r.d.Self) && st.argv[1] == "internal" && st.argv[2] == "launch"
	if !st.ours {
		return st, nil
	}
	_, err := output(ctx, st.argv, r.d.Machine.Host.Environ)
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		st.exit = exit.ExitCode()
		return st, nil
	}
	return st, err
}

// output runs argv in its own process group, stdin empty and stderr dropped, and returns
// what it printed on stdout. At the deadline the whole group is killed.
func output(ctx context.Context, argv, env []string) (string, error) {
	var out bytes.Buffer
	err := agent.RunGroup(ctx, argv[0], argv[1:], func(cmd *exec.Cmd) {
		cmd.Env, cmd.Stdout, cmd.Stderr = env, &out, io.Discard
	})
	return out.String(), err
}

func firstLine(s string) string {
	first, _, _ := strings.Cut(s, "\n")
	return first
}
