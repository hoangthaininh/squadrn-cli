package claude

import (
	"context"
	"encoding/json"
	"fmt"
	"io"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/secret"
)

// Detect finds claude on PATH, past the shims, and reads its version.
func (c *Claude) Detect(ctx context.Context) (agent.Install, error) {
	return c.host.Detect(ctx, c.Name())
}

// Status runs claude auth status in the account's directory. It prints JSON and exits 0
// when signed in, 1 when not (CLI reference, claude auth status); it spends no tokens.
func (c *Claude) Status(ctx context.Context, a profile.Account) (agent.AuthStatus, error) {
	path, err := c.host.Locate(c.Name())
	if err != nil {
		return agent.AuthStatus{}, err
	}
	out, code, err := c.host.Probe(ctx, path, []string{"auth", "status"}, c.Env(a, profile.Workspace{}))
	if err != nil {
		return agent.AuthStatus{}, err
	}
	if code != 0 && code != 1 {
		return agent.AuthStatus{}, &agent.ExitError{Name: c.Name(), Code: code}
	}
	var s struct {
		LoggedIn   bool   `json:"loggedIn"`
		AuthMethod string `json:"authMethod"`
	}
	if err := json.Unmarshal(out, &s); err != nil {
		return agent.AuthStatus{}, fmt.Errorf("claude auth status: %w", err)
	}
	if !s.LoggedIn {
		return agent.AuthStatus{}, nil
	}
	return agent.AuthStatus{LoggedIn: true, Method: method(s.AuthMethod, a.Auth)}, nil
}

// method maps authMethod to the profile's auth. Both a setup-token and Workload Identity
// Federation report oauth_token (checked on 2.1.337), so the account's own auth decides;
// third_party and values not known yet map to "".
func method(authMethod string, declared profile.Auth) profile.Auth {
	switch authMethod {
	case "claude.ai":
		return profile.AuthSubscription
	case "api_key", "api_key_helper":
		return profile.AuthAPIKey
	case "oauth_token":
		if declared == profile.AuthWIF {
			return profile.AuthWIF
		}
		return profile.AuthSubscription
	}
	return ""
}

// Login runs the official sign-in for the account's auth (spec "sqd account login"): claude
// auth login for a subscription; for an api-key account, only a check that its secret
// resolves; for WIF, the steps to create a federation rule, since CI signs in by itself.
func (c *Claude) Login(ctx context.Context, a profile.Account, t agent.Terminal) error {
	switch a.Auth {
	case profile.AuthAPIKey:
		r, err := secret.For(a.Secret)
		if err != nil {
			return err
		}
		v, err := r.Resolve(ctx, a.Secret)
		if err != nil {
			return err
		}
		v.Wipe()
		return nil
	case profile.AuthWIF:
		out := t.Out
		if out == nil {
			out = io.Discard
		}
		_, err := fmt.Fprintln(out, msg.Text("login.wif", nil))
		return err
	}
	return c.host.Interact(ctx, c.Name(), []string{"auth", "login"}, c.Env(a, profile.Workspace{}), t)
}
