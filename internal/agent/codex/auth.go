package codex

import (
	"bytes"
	"context"
	"io"
	"path/filepath"
	"strings"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/secret"
)

// Detect finds codex on PATH, past the shims, and reads its version.
func (c *Codex) Detect(ctx context.Context) (agent.Install, error) {
	return c.host.Detect(ctx, c.Name())
}

// Status runs codex login status in the account's CODEX_HOME. It reports on stderr, stdout
// empty, and exits 1 when not signed in (checked on codex-cli 0.171.0). Only the start of
// the first line is read: the rest may name part of a key, and it is never shown.
func (c *Codex) Status(ctx context.Context, a profile.Account) (agent.AuthStatus, error) {
	path, err := c.host.Locate(c.Name())
	if err != nil {
		return agent.AuthStatus{}, err
	}
	out, code, err := c.host.ProbeStderr(ctx, path, []string{"login", "status"}, c.Env(a, profile.Workspace{}))
	if err != nil {
		return agent.AuthStatus{}, err
	}
	switch code {
	case 0:
	case 1:
		return agent.AuthStatus{Hidden: agent.Hidden(filepath.Join(c.homes.Dir(a), "auth.json"))}, nil
	default:
		return agent.AuthStatus{}, &agent.ExitError{Name: c.Name(), Code: code}
	}
	first, _, _ := strings.Cut(string(out), "\n")
	switch {
	case strings.HasPrefix(first, "Logged in using ChatGPT"):
		return agent.AuthStatus{LoggedIn: true, Method: profile.AuthSubscription, Source: "chatgpt"}, nil
	case strings.HasPrefix(first, "API key configured"), strings.HasPrefix(first, "Logged in using an API key"):
		return agent.AuthStatus{LoggedIn: true, Method: profile.AuthAPIKey, Source: "api_key"}, nil
	}
	return agent.AuthStatus{LoggedIn: true}, nil
}

// Login runs the official sign-in (spec "sqd account login"): codex login for a
// subscription; for an api-key account, codex login --with-api-key with the key on stdin,
// never in an argument; nothing for WIF, which signs in from CI.
func (c *Codex) Login(ctx context.Context, a profile.Account, t agent.Terminal) error {
	vars := c.Env(a, profile.Workspace{})
	switch a.Auth {
	case profile.AuthWIF:
		return nil
	case profile.AuthAPIKey:
		r, err := secret.For(a.Secret)
		if err != nil {
			return err
		}
		v, err := r.Resolve(ctx, a.Secret)
		if err != nil {
			return err
		}
		defer v.Wipe()
		t.In = io.MultiReader(bytes.NewReader(v.Reveal()), strings.NewReader("\n"))
		return c.host.Interact(ctx, c.Name(), []string{"login", "--with-api-key"}, vars, t)
	}
	return c.host.Interact(ctx, c.Name(), []string{"login"}, vars, t)
}

// Logout runs codex logout in the account's CODEX_HOME. Codex refuses it for WIF, where the
// environment signs in (Codex auth).
func (c *Codex) Logout(ctx context.Context, a profile.Account, t agent.Terminal) error {
	return c.host.Interact(ctx, c.Name(), []string{"logout"}, c.Env(a, profile.Workspace{}), t)
}
