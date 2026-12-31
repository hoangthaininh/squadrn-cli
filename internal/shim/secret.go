package shim

import (
	"context"
	"time"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/compat"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/secret"
	"github.com/hoangthaininh/squadrn-cli/internal/workspace"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// An account that signs in with a token gets it here and nowhere else (ADR 0078): a Plan, and
// so sqd which and sqd env, holds the reference; the value goes from the secret backend into
// the environment of the agent this process becomes.

// startSecret is the secret acct signs in with when its agent runs args; nil when it has none
// or args must work without it, as claude setup-token does.
func startSecret(m workspace.Machine, acct profile.Account, args []string) *agent.StartSecret {
	s, ok := m.Adapter(acct.Agent).StartSecret(acct)
	if !ok {
		return nil
	}
	if a, _ := compat.For(string(acct.Agent)); a.WorksSignedOut(args) {
		return nil
	}
	return &s
}

// missingSecret is startSecret for a claude that inherits its account through
// CLAUDE_CONFIG_DIR, as one started from inside a session does; nil when the token is
// inherited too.
func missingSecret(m workspace.Machine, getenv func(string) string, args []string) *agent.StartSecret {
	name, ok := m.Homes().Named(profile.AgentClaude, getenv(agent.AccountVar(profile.AgentClaude)))
	if !ok {
		return nil
	}
	acct, ok := m.Profile.Accounts[name]
	if !ok || acct.Agent != profile.AgentClaude {
		return nil
	}
	s := startSecret(m, acct, args)
	if s == nil || getenv(s.Var) != "" {
		return nil
	}
	return s
}

// presentTimeout bounds the question whether a secret that did not resolve is there at all.
const presentTimeout = 500 * time.Millisecond

// withSecret returns environ with s set to its value, read through the resolver find returns.
// Without a value the agent must not start: it would use a login left in the account's folder.
func withSecret(environ []string, s agent.StartSecret, getenv func(string) string, find func(secret.Ref) (secret.Resolver, error)) ([]string, error) {
	unresolved := msg.New("secret.unresolved", map[string]string{"ref": string(s.Ref), "backend": s.Ref.Backend()})
	r, err := find(s.Ref)
	if err != nil {
		return nil, unresolved
	}
	v, err := r.Resolve(context.Background(), s.Ref)
	if err != nil {
		// Not there and locked are fixed in different ways, so they are told apart.
		ctx, cancel := context.WithTimeout(context.Background(), presentTimeout)
		defer cancel()
		if home, err := xdg.Home(getenv); err == nil {
			if there, err := secret.Present(ctx, s.Ref, getenv, home); err == nil && !there {
				return nil, agent.TokenMissing(s.Account, s.Ref)
			}
		}
		return nil, unresolved
	}
	defer v.Wipe()
	return agent.Apply(environ, []agent.EnvVar{agent.Set(s.Var, string(v.Reveal()))}), nil
}
