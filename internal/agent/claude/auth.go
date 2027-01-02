package claude

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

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
// when signed in, 1 when not (CLI reference, claude auth status); it spends no tokens. An
// oauth-token account is asked with a placeholder: Claude Code says oauth_token for any value
// (checked on 2.1.352), so the answer tells whether something else, such as an apiKeyHelper,
// would be used instead, and the token stays where it is.
func (c *Claude) Status(ctx context.Context, a profile.Account) (agent.AuthStatus, error) {
	vars := c.Env(a, profile.Workspace{})
	if a.Auth != profile.AuthOAuthToken {
		return c.status(ctx, a, vars)
	}
	st, err := c.status(ctx, a, append(vars, agent.Set(tokenVar, placeholder)))
	if err == nil && st.Method == profile.AuthOAuthToken {
		st.Unchecked = true
		st.Email, st.Org, st.Plan = "", "", "" // nothing it says is about the real token
		st.Expires = a.TokenEnd()
	}
	return st, err
}

// placeholder stands for the token in Status; it is no secret.
const placeholder = "squadrn-placeholder"

// StoredLogin reports whether the account's folder also holds a claude.ai login, which a
// claude started without the account's token would use.
func (c *Claude) StoredLogin(ctx context.Context, a profile.Account) (bool, error) {
	st, err := c.status(ctx, a, c.Env(a, profile.Workspace{}))
	return st.Source == "claude.ai", err
}

func (c *Claude) status(ctx context.Context, a profile.Account, vars []agent.EnvVar) (agent.AuthStatus, error) {
	path, err := c.host.Locate(c.Name())
	if err != nil {
		return agent.AuthStatus{}, err
	}
	out, code, err := c.host.Probe(ctx, path, []string{"auth", "status"}, vars)
	if err != nil {
		return agent.AuthStatus{}, err
	}
	if code != 0 && code != 1 {
		return agent.AuthStatus{}, &agent.ExitError{Name: c.Name(), Code: code}
	}
	st, err := parseStatus(out, a.Auth)
	st.Hidden = err == nil && !st.LoggedIn && agent.Hidden(filepath.Join(c.homes.Dir(a), signInFile))
	return st, err
}

// signInFile is where Claude Code keeps a sign-in in the account's folder, on Linux always and on
// macOS when the Keychain is not used. squadrn never opens it.
const signInFile = ".credentials.json"

// parseStatus reads the JSON of claude auth status; declared is the account's auth.
func parseStatus(out []byte, declared profile.Auth) (agent.AuthStatus, error) {
	var s struct {
		LoggedIn   bool   `json:"loggedIn"`
		AuthMethod string `json:"authMethod"`
		Email      string `json:"email"`
		OrgName    string `json:"orgName"`
		// Not in the CLI reference; seen on 2.1.346 for claude.ai sign-ins (ADR 0045).
		Subscription string `json:"subscriptionType"`
		ConfigDir    string `json:"configDirectory"` // v2.1.268 and later
		// loginExpiresAt, v2.1.318 and later: a date, or null (CLI reference). Raw, so a
		// form other than an RFC 3339 string is ignored instead of failing the status.
		LoginExpiresAt json.RawMessage `json:"loginExpiresAt"`
	}
	if err := json.Unmarshal(out, &s); err != nil {
		return agent.AuthStatus{}, fmt.Errorf("claude auth status: %w", err)
	}
	st := agent.AuthStatus{ConfigDir: s.ConfigDir}
	if !s.LoggedIn {
		return st, nil
	}
	st.LoggedIn, st.Method, st.Source, st.Email, st.Org = true, method(s.AuthMethod, declared), s.AuthMethod, s.Email, s.OrgName
	// Only a claude.ai sign-in is on a subscription plan; an API key bills the Console.
	if plan := strings.ToLower(s.Subscription); s.AuthMethod == "claude.ai" && profile.ValidPlan(plan) && plan != "api" {
		st.Plan = plan
	}
	var expires string
	if json.Unmarshal(s.LoginExpiresAt, &expires) == nil {
		if t, err := time.Parse(time.RFC3339, expires); err == nil {
			st.Expires = t
		}
	}
	return st, nil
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
		if declared == profile.AuthWIF || declared == profile.AuthOAuthToken {
			return declared
		}
		return profile.AuthSubscription
	}
	return ""
}

// Login runs the official sign-in for the account's auth (spec "sqd account login"): claude
// auth login for a subscription; for an api-key or oauth-token account, only a check that its
// secret resolves; for WIF, the steps to create a federation rule, since CI signs in by itself.
func (c *Claude) Login(ctx context.Context, a profile.Account, t agent.Terminal) error {
	switch a.Auth {
	case profile.AuthAPIKey, profile.AuthOAuthToken:
		r, err := secret.For(a.Secret)
		if err != nil {
			return err
		}
		v, err := r.Resolve(ctx, a.Secret)
		if err != nil {
			return err
		}
		defer v.Wipe()
		if a.Auth == profile.AuthOAuthToken {
			return agent.TokenShape(v, a.Secret, "sqd account token "+a.Name)
		}
		return nil
	case profile.AuthWIF:
		out := t.Out
		if out == nil {
			out = io.Discard
		}
		_, err := fmt.Fprintln(out, msg.Text("login.wif", nil))
		return err
	}
	return c.host.Interact(ctx, c.Name(), LoginArgs(a), c.Env(a, profile.Workspace{}), t)
}

// LoginArgs is the claude auth login command line for a: --console for an account that
// signs in to the Claude Console without an API key (plan api), and --email to fill in the
// account's identity, so the sign-in starts on the right address (CLI reference).
func LoginArgs(a profile.Account) []string {
	args := []string{"auth", "login"}
	if a.Plan == "api" {
		args = append(args, "--console")
	}
	if a.Identity != "" {
		args = append(args, "--email", a.Identity)
	}
	return args
}

// Logout runs claude auth logout in the account's folder; an api-key or WIF account has no
// stored sign-in, and Claude Code says so itself.
func (c *Claude) Logout(ctx context.Context, a profile.Account, t agent.Terminal) error {
	return c.host.Interact(ctx, c.Name(), []string{"auth", "logout"}, c.Env(a, profile.Workspace{}), t)
}
