package claude

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/agent/agenttest"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
)

// fakeClaude prints what Claude Code 2.1.337 prints: the version, and the JSON of auth
// status with exit 1 when not signed in (checked on a machine, CLI reference).
const fakeClaude = `case "$1 $2" in
"--version ") echo "2.1.337 (Claude Code)" ;;
"auth status")
  echo "status $CLAUDE_CONFIG_DIR ${ANTHROPIC_API_KEY-unset} token=${CLAUDE_CODE_OAUTH_TOKEN-unset}" >> "$LOG"
  [ "$METHOD" = none ] && { printf '{"loggedIn": false, "authMethod": "none"}\n'; exit 1; }
  [ "$METHOD" = broken ] && { echo "not json"; exit 0; }
  [ "$METHOD" = crash ] && exit 3
  [ "$METHOD" = full ] && { printf '{"loggedIn": true, "authMethod": "claude.ai", "email": "dev@acme.com", "orgName": "Acme Inc.", "configDirectory": "%s", "loginExpiresAt": "2027-01-31T00:00:00Z"}\n' "$CLAUDE_CONFIG_DIR"; exit 0; }
  [ "$METHOD" = numeric ] && { printf '{"loggedIn": true, "authMethod": "claude.ai", "loginExpiresAt": 1798675200000}\n'; exit 0; }
  printf '{"loggedIn": true, "authMethod": "%s", "email": "dev@acme.com"}\n' "$METHOD" ;;
"plugin list")
  echo "plugins $CLAUDE_CODE_PLUGIN_DIRS" >> "$LOG"
  [ "$PLUGINS" = crash ] && exit 2
  printf '%s\n' "${PLUGINS:-[]}" ;;
"auth login") echo "login $CLAUDE_CONFIG_DIR ${ANTHROPIC_API_KEY-unset}" >> "$LOG"; exit ${LOGIN_EXIT:-0} ;;
*) echo "unexpected $*" >> "$LOG"; exit 9 ;;
esac`

func fake(t *testing.T, env ...string) (*Claude, string) {
	t.Helper()
	path := agenttest.Fake(t, "claude", fakeClaude)
	host := agent.Host{Find: agenttest.Find(path), Environ: append([]string{"PATH=/usr/bin:/bin", "ANTHROPIC_API_KEY=sk-from-shell"}, env...)}
	return New(agent.Homes{Dirs: planDirs}, "1.0.0", host), path
}

var acme = profile.Account{Name: "acme-claude", Agent: profile.AgentClaude, Plan: "team", Auth: profile.AuthSubscription}

func TestDetect(t *testing.T) {
	c, path := fake(t)
	got, err := c.Detect(context.Background())
	if err != nil || got != (agent.Install{Path: path, Version: "2.1.337"}) {
		t.Errorf("Detect = %+v, %v", got, err)
	}
	missing := New(agent.Homes{Dirs: planDirs}, "1.0.0", agent.Host{Find: agenttest.Find("/nowhere/codex")})
	if _, err := missing.Detect(context.Background()); !errors.Is(err, agent.ErrNotInstalled) {
		t.Errorf("Detect without claude = %v, want ErrNotInstalled", err)
	}
}

func TestStatus_MapsAuthMethod(t *testing.T) {
	cases := []struct {
		method string
		auth   profile.Auth
		want   agent.AuthStatus
	}{
		{"none", profile.AuthSubscription, agent.AuthStatus{}},
		{"claude.ai", profile.AuthSubscription, agent.AuthStatus{LoggedIn: true, Method: profile.AuthSubscription}},
		{"api_key", profile.AuthSubscription, agent.AuthStatus{LoggedIn: true, Method: profile.AuthAPIKey}},
		{"api_key_helper", profile.AuthAPIKey, agent.AuthStatus{LoggedIn: true, Method: profile.AuthAPIKey}},
		// setup-token and WIF both report oauth_token (checked on 2.1.337).
		{"oauth_token", profile.AuthSubscription, agent.AuthStatus{LoggedIn: true, Method: profile.AuthSubscription}},
		{"oauth_token", profile.AuthWIF, agent.AuthStatus{LoggedIn: true, Method: profile.AuthWIF}},
		{"third_party", profile.AuthSubscription, agent.AuthStatus{LoggedIn: true}},
		{"something_new", profile.AuthSubscription, agent.AuthStatus{LoggedIn: true}},
	}
	for _, tc := range cases {
		c, path := fake(t, "METHOD="+tc.method)
		a := acme
		a.Auth = tc.auth
		got, err := c.Status(context.Background(), a)
		if got.LoggedIn && got.Source != tc.method {
			t.Errorf("%s: Source = %q", tc.method, got.Source)
		}
		got.Source, got.Email, got.Org, got.ConfigDir, got.Expires = "", "", "", "", time.Time{} // TestStatus_ReadsAccountFields
		if err != nil || got != tc.want {
			t.Errorf("%s with %s: Status = %+v, %v; want %+v", tc.method, tc.auth, got, err, tc.want)
		}
		// Status runs in the account's directory, with the shell's key unset.
		if log := agenttest.Log(t, path); !strings.Contains(log, "accounts/claude/acme-claude unset") {
			t.Errorf("auth status ran with %q", log)
		}
	}
}

// An oauth-token account is asked with a placeholder, never with the token: the answer says
// which source wins, and nothing about whether the token works.
func TestStatus_OAuthToken(t *testing.T) {
	t.Setenv("SQD_TEST_TOKEN", "sk-ant-oat01-SENTINEL")
	a := profile.Account{Name: "acme-2", Agent: profile.AgentClaude, Auth: profile.AuthOAuthToken, Secret: "env:SQD_TEST_TOKEN", SecretExpires: "2027-12-31"} //nolint:gosec // a reference to a test variable, not a secret
	c, path := fake(t, "METHOD=oauth_token", "CLAUDE_CODE_OAUTH_TOKEN=sk-from-shell")
	got, err := c.Status(context.Background(), a)
	want := agent.AuthStatus{LoggedIn: true, Unchecked: true, Method: profile.AuthOAuthToken, Source: "oauth_token", Expires: a.TokenEnd()}
	if err != nil || got != want {
		t.Errorf("Status = %+v, %v; want %+v", got, err, want)
	}
	if log := agenttest.Log(t, path); !strings.Contains(log, "token="+placeholder) || strings.Contains(log, "sk-") {
		t.Errorf("auth status ran with %q", log)
	}
	c, _ = fake(t, "METHOD=api_key_helper")
	if got, err := c.Status(context.Background(), a); err != nil || got.Unchecked || got.Method != profile.AuthAPIKey {
		t.Errorf("with an apiKeyHelper: Status = %+v, %v", got, err)
	}
}

// StoredLogin asks without any token, so what answers is the login kept in the folder.
func TestStoredLogin(t *testing.T) {
	a := profile.Account{Name: "acme-2", Agent: profile.AgentClaude, Auth: profile.AuthOAuthToken, Secret: "pass:x"}
	for method, want := range map[string]bool{"claude.ai": true, "none": false, "api_key_helper": false} {
		c, path := fake(t, "METHOD="+method, "CLAUDE_CODE_OAUTH_TOKEN=sk-from-shell")
		if got, err := c.StoredLogin(context.Background(), a); err != nil || got != want {
			t.Errorf("%s: StoredLogin = %v, %v", method, got, err)
		}
		if log := agenttest.Log(t, path); !strings.Contains(log, "token=unset") {
			t.Errorf("auth status ran with %q", log)
		}
	}
}

// The variables sqd env and sqd which print never hold a token; StartSecret names it.
func TestStartSecret(t *testing.T) {
	c := New(agent.Homes{Dirs: planDirs}, "1.0.0", agent.Host{})
	for _, auth := range profile.AuthNames() {
		a := profile.Account{Name: "x", Agent: profile.AgentClaude, Auth: profile.Auth(auth), Secret: "pass:claude/x"}
		s, ok := c.StartSecret(a)
		if want := a.Auth == profile.AuthOAuthToken; ok != want || ok && s != (agent.StartSecret{Account: "x", Var: tokenVar, Ref: "pass:claude/x"}) {
			t.Errorf("%s: StartSecret = %+v, %v", auth, s, ok)
		}
		if a.Auth == profile.AuthWIF {
			continue // CI sets its own variables
		}
		for _, v := range c.Env(a, profile.Workspace{}) {
			if v.Name == tokenVar && v != agent.Unset(tokenVar) {
				t.Errorf("%s: Env sets %s", auth, tokenVar)
			}
		}
	}
}

func TestStatus_Failures(t *testing.T) {
	for _, method := range []string{"broken", "crash"} {
		c, _ := fake(t, "METHOD="+method)
		if _, err := c.Status(context.Background(), acme); err == nil {
			t.Errorf("%s: Status returned no error", method)
		}
	}
}

func TestLogin_Subscription(t *testing.T) {
	c, path := fake(t)
	var out bytes.Buffer
	if err := c.Login(context.Background(), acme, agent.Terminal{Out: &out, Err: &out}); err != nil {
		t.Fatal(err)
	}
	if log := agenttest.Log(t, path); !strings.Contains(log, "login /home/you/.local/share/squadrn/accounts/claude/acme-claude unset") {
		t.Errorf("auth login ran with %q", log)
	}
	c, _ = fake(t, "LOGIN_EXIT=1")
	var exit *agent.ExitError
	if err := c.Login(context.Background(), acme, agent.Terminal{Out: &out, Err: &out}); !errors.As(err, &exit) || exit.Code != 1 {
		t.Errorf("failed login = %v", err)
	}
}

// An api-key account has no login step: Login only checks that the reference resolves,
// and never prints the value.
func TestLogin_APIKeyChecksTheSecret(t *testing.T) {
	c, path := fake(t)
	t.Setenv("SQD_TEST_KEY", "sk-test-SENTINEL-login")
	a := profile.Account{Name: "ci", Agent: profile.AgentClaude, Plan: "api", Auth: profile.AuthAPIKey, Secret: "env:SQD_TEST_KEY"} //nolint:gosec // a reference to a test variable, not a secret
	var out bytes.Buffer
	if err := c.Login(context.Background(), a, agent.Terminal{Out: &out, Err: &out}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "SENTINEL") || agenttest.Log(t, path) != "" {
		t.Errorf("output %q, agent log %q", out.String(), agenttest.Log(t, path))
	}
	a.Secret = "env:SQD_TEST_MISSING"
	if err := c.Login(context.Background(), a, agent.Terminal{Out: &out, Err: &out}); err == nil {
		t.Error("an unresolvable reference passed")
	}
}

func TestLogin_WIFPrintsInstructions(t *testing.T) {
	c, path := fake(t)
	a := profile.Account{Name: "ci", Agent: profile.AgentClaude, Plan: "api", Auth: profile.AuthWIF}
	var out bytes.Buffer
	if err := c.Login(context.Background(), a, agent.Terminal{Out: &out, Err: &out}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "federation rule") || agenttest.Log(t, path) != "" {
		t.Errorf("output %q, agent log %q", out.String(), agenttest.Log(t, path))
	}
}

func TestClaude_IsAnAdapter(t *testing.T) {
	var _ agent.Adapter = New(agent.Homes{Dirs: planDirs}, "1.0.0", agent.Host{})
}

func TestStatus_ReadsAccountFields(t *testing.T) {
	c, _ := fake(t, "METHOD=full")
	got, err := c.Status(context.Background(), acme)
	if err != nil {
		t.Fatal(err)
	}
	want := agent.AuthStatus{LoggedIn: true, Method: profile.AuthSubscription, Source: "claude.ai", Email: "dev@acme.com", Org: "Acme Inc.",
		ConfigDir: "/home/you/.local/share/squadrn/accounts/claude/acme-claude", Expires: time.Date(2027, 1, 31, 0, 0, 0, 0, time.UTC)}
	if !strings.HasSuffix(got.ConfigDir, "accounts/claude/acme-claude") {
		t.Errorf("ConfigDir = %q", got.ConfigDir)
	}
	got.ConfigDir = want.ConfigDir
	if got != want {
		t.Errorf("Status = %+v, want %+v", got, want)
	}
	// An expiry in another form is ignored, not a failure.
	c, _ = fake(t, "METHOD=numeric")
	got, err = c.Status(context.Background(), acme)
	if err != nil || !got.LoggedIn || !got.Expires.IsZero() {
		t.Errorf("numeric expiry: Status = %+v, %v", got, err)
	}
}

func TestPluginLoaded_FindsTheCorePlugin(t *testing.T) {
	cases := []struct {
		list          string
		loaded, known bool
	}{
		{`[{"id": "squadrn-core@inline", "enabled": true}]`, true, true},
		{`[{"id": "squadrn-core@inline", "enabled": false}]`, false, true},
		{`[{"name": "squadrn-core@inline"}]`, true, true},
		{`{"plugins": [{"id": "other@market"}]}`, false, true},
		{`{"squadrn-core@inline": {"enabled": true}}`, true, true},
		{`["squadrn-core@inline"]`, true, true},
		{`[]`, false, true},
		{`squadrn-core@inline  enabled`, false, false},
		{`{"loaded": [], "errors": [{"id": "squadrn-core@inline", "error": "blocked by managed settings"}]}`, false, true},
		{`[{"plugin": {"id": "squadrn-core@inline"}, "enabled": false}]`, false, true},
		{`[{"id": "squadrn-core@inline", "status": "failed"}]`, false, true},
		{`[{"id": "squadrn-core@inline", "status": "loaded", "errors": []}]`, true, true},
		{`{"squadrn-core@inline": {"enabled": false}}`, false, true},
	}
	for _, tc := range cases {
		c, path := fake(t, "PLUGINS="+tc.list)
		loaded, known, err := c.PluginLoaded(context.Background(), acme, CorePlugin)
		if err != nil || loaded != tc.loaded || known != tc.known {
			t.Errorf("%s: PluginLoaded = %v, %v, %v; want %v, %v", tc.list, loaded, known, err, tc.loaded, tc.known)
		}
		if log := agenttest.Log(t, path); !strings.Contains(log, "plugins /home/you/.local/share/squadrn/core/1.0.0/plugins") {
			t.Errorf("plugin list ran with %q", log)
		}
	}
	c, _ := fake(t, "PLUGINS=crash")
	if _, _, err := c.PluginLoaded(context.Background(), acme, CorePlugin); err == nil {
		t.Error("a failing plugin list gave no error")
	}
}

// subscriptionType, which claude auth status gives for claude.ai sign-ins on 2.1.346, names
// the plan; a value outside the profile's list is left out rather than guessed (ADR 0045).
func TestParseStatus_ReadsThePlan(t *testing.T) {
	for in, want := range map[string]string{"team": "team", "Max": "max", "pro": "pro", "free": "", "api": "", "": ""} {
		out := []byte(`{"loggedIn": true, "authMethod": "claude.ai", "subscriptionType": "` + in + `"}`)
		st, err := parseStatus(out, profile.AuthSubscription)
		if err != nil || st.Plan != want {
			t.Errorf("subscriptionType %q: Plan = %q, %v; want %q", in, st.Plan, err, want)
		}
	}
}

// Nobody signed in, and a sign-in file that may not be read from here: the answer says nothing.
func TestStatus_HiddenSignIn(t *testing.T) {
	c, _ := fake(t, "METHOD=none")
	c.homes.Dirs.Data = t.TempDir()
	file := filepath.Join(c.homes.Dir(acme), ".credentials.json")
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if got, err := c.Status(context.Background(), acme); err != nil || got.Hidden {
		t.Errorf("no file: %+v, %v", got, err)
	}
	if err := os.Symlink(os.DevNull, file); err != nil { // as the sandbox on Linux shows it
		t.Fatal(err)
	}
	if got, err := c.Status(context.Background(), acme); err != nil || !got.Hidden || got.LoggedIn {
		t.Errorf("hidden: %+v, %v", got, err)
	}
	c.host.Environ = append(c.host.Environ, "METHOD=claude.ai")
	if got, err := c.Status(context.Background(), acme); err != nil || got.Hidden || !got.LoggedIn {
		t.Errorf("signed in all the same: %+v, %v", got, err)
	}
}
