package cli

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/secret"
	"github.com/hoangthaininh/squadrn-cli/internal/ui"
	"github.com/hoangthaininh/squadrn-cli/internal/workspace"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// signIn is what an agent said about one account; known is false when it was not asked or
// gave no answer squadrn can read.
type signIn struct {
	agent.AuthStatus
	known bool
	// noSecret is an account whose token is not where the profile says; it counts as signed
	// out, since claude does not start for it.
	noSecret bool
}

// signIns asks the agents, in parallel and with the doctor's deadline, how the accounts named
// are signed in. It spends no tokens and reads no credential: the agent's own status command
// answers. An account that signs in from CI, or whose agent is missing, slow or unreadable, is
// not known.
func (a *app) signIns(ctx context.Context, m workspace.Machine, names []string) (map[string]signIn, error) {
	if m.Host.Binary == "" {
		home, err := xdg.Home(a.getenv)
		if err != nil {
			return nil, msg.New("state.no_home", nil)
		}
		if m.Host, err = a.host(home, m.Dirs); err != nil {
			return nil, err
		}
	}
	found := make([]signIn, len(names))
	done := a.printer().Progress(msg.Text("sync.progress_signin", nil))
	var wg sync.WaitGroup
	for i, name := range names {
		acct := m.Profile.Accounts[name]
		if acct.Auth == profile.AuthWIF {
			continue // the variables it signs in with are set in CI, not here
		}
		ad := m.Adapter(acct.Agent)
		wg.Go(func() {
			ctx, cancel := context.WithTimeout(ctx, doctorTimeout)
			defer cancel()
			if acct.Auth == profile.AuthOAuthToken {
				if ok, err := secret.Present(ctx, acct.Secret, a.getenv, m.Host.Home); err == nil && !ok {
					found[i] = signIn{known: true, noSecret: true}
					return
				}
			}
			st, err := ad.Status(ctx, acct)
			found[i] = signIn{AuthStatus: st, known: err == nil}
		})
	}
	wg.Wait()
	done()
	out := make(map[string]signIn, len(names))
	for i, name := range names {
		out[name] = found[i]
	}
	return out, nil
}

// label is how s reads in a table.
func (s signIn) label(ag profile.Agent) string {
	if !s.known {
		return msg.Text("account.method.unknown", nil)
	}
	return agent.SignInLabel(ag, s.AuthStatus)
}

// summary is label with the plan and the end of the login, when the agent says them.
func (s signIn) summary(ag profile.Agent) string {
	parts := []string{s.label(ag)}
	if s.Plan != "" {
		parts = append(parts, msg.Text("account.login.plan", map[string]string{"plan": s.Plan}))
	}
	if day := s.expires(); day != "" {
		parts = append(parts, msg.Text("account.login.until", map[string]string{"date": day}))
	}
	return strings.Join(parts, ", ")
}

// expires is the day the stored login ends, "" when the agent does not say.
func (s signIn) expires() string {
	if s.Expires.IsZero() {
		return ""
	}
	return s.Expires.Local().Format(time.DateOnly)
}

// json is s for --json. The email and the organization are the person's own data, so only
// account show, which is about one account, includes them.
func (s signIn) json(personal bool) map[string]any {
	state := "unknown"
	switch {
	case s.Unchecked: // the agent takes any token without looking at it
	case s.known && s.LoggedIn:
		state = "signed_in"
	case s.known:
		state = "signed_out"
	}
	out := map[string]any{"state": state, "method": nullable(s.Source), "plan": nullable(s.Plan), "expires_at": nil}
	if !s.Expires.IsZero() {
		out["expires_at"] = s.Expires.UTC().Format(time.RFC3339)
	}
	if personal {
		out["email"], out["organization"] = nullable(s.Email), nullable(s.Org)
	}
	return out
}

// warnSignIn warns when acct is not signed in the way the profile says, as doctor does.
// Without personal, a warning about the person names no email, as json does (ADR 0064).
func warnSignIn(p *ui.Printer, acct profile.Account, s signIn, personal bool) {
	if !s.known {
		return
	}
	if s.noSecret {
		p.Warn(agent.TokenMissing(acct.Name, acct.Secret))
		return
	}
	e := agent.SignInProblem(acct, s.AuthStatus)
	switch {
	case e == nil:
	case e.Code == "auth.identity_mismatch" && !personal:
		p.WarnLine(msg.Text("account.other_identity", map[string]string{"account": acct.Name}))
	default:
		p.Warn(e)
	}
}
