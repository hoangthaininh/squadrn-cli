package codex

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/agent/agenttest"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
)

// fakeCodex prints what codex-cli 0.171.0 prints, login status on stderr with stdout empty
// (checked on a machine with a fake key).
const fakeCodex = `echo "argv $* home=$CODEX_HOME key=${CODEX_API_KEY-unset}" >> "$LOG"
case "$1 $2" in
"--version ") echo "codex-cli 0.171.0" ;;
"login status")
  case "$STATUS" in
  none) echo "Not logged in" >&2; exit 1 ;;
  chatgpt) echo "Logged in using ChatGPT" >&2 ;;
  apikey) echo "API key configured - sk-proj-***-0000" >&2; echo "Authentication is checked when you send a request." >&2 ;;
  crash) exit 4 ;;
  *) echo "Logged in somehow new" >&2 ;;
  esac ;;
"login --with-api-key") cat > "$(dirname "$LOG")/stdin" ;;
"login ") exit ${LOGIN_EXIT:-0} ;;
*) exit 9 ;;
esac`

func fake(t *testing.T, env ...string) (*Codex, string) {
	t.Helper()
	path := agenttest.Fake(t, "codex", fakeCodex)
	host := agent.Host{Find: agenttest.Find(path), Environ: append([]string{"PATH=/usr/bin:/bin", "CODEX_API_KEY=sk-from-shell"}, env...)}
	return New(agent.Homes{Dirs: planDirs}, nil, host), path
}

var acme = profile.Account{Name: "acme-codex", Agent: profile.AgentCodex, Auth: profile.AuthSubscription}

func TestDetect(t *testing.T) {
	c, path := fake(t)
	got, err := c.Detect(context.Background())
	if err != nil || got != (agent.Install{Path: path, Version: "0.171.0"}) {
		t.Errorf("Detect = %+v, %v", got, err)
	}
}

func TestStatus_ReadsTheFirstLine(t *testing.T) {
	cases := map[string]agent.AuthStatus{
		"none":    {},
		"chatgpt": {LoggedIn: true, Method: profile.AuthSubscription, Source: "chatgpt"},
		"apikey":  {LoggedIn: true, Method: profile.AuthAPIKey, Source: "api_key"},
		"other":   {LoggedIn: true},
	}
	for status, want := range cases {
		c, path := fake(t, "STATUS="+status)
		got, err := c.Status(context.Background(), acme)
		if err != nil || got != want {
			t.Errorf("%s: Status = %+v, %v; want %+v", status, got, err, want)
		}
		if log := agenttest.Log(t, path); !strings.Contains(log, "home=/home/you/.local/share/squadrn/accounts/codex/acme-codex key=unset") {
			t.Errorf("login status ran with %q", log)
		}
	}
	c, _ := fake(t, "STATUS=crash")
	var exit *agent.ExitError
	if _, err := c.Status(context.Background(), acme); !errors.As(err, &exit) || exit.Code != 4 {
		t.Errorf("crash: Status error = %v", err)
	}
}

func TestLogin_Subscription(t *testing.T) {
	c, path := fake(t)
	var out bytes.Buffer
	if err := c.Login(context.Background(), acme, agent.Terminal{Out: &out, Err: &out}); err != nil {
		t.Fatal(err)
	}
	if log := agenttest.Log(t, path); !strings.Contains(log, "argv login home=") {
		t.Errorf("codex login ran as %q", log)
	}
}

// The key reaches codex on stdin only: never in its arguments, environment or output.
func TestLogin_APIKeyGoesThroughStdin(t *testing.T) {
	c, path := fake(t)
	t.Setenv("SQD_TEST_KEY", "sk-test-SENTINEL-codex")
	a := profile.Account{Name: "acme-codex-ci", Agent: profile.AgentCodex, Auth: profile.AuthAPIKey, Secret: "env:SQD_TEST_KEY"} //nolint:gosec // a reference to a test variable, not a secret
	var out bytes.Buffer
	if err := c.Login(context.Background(), a, agent.Terminal{Out: &out, Err: &out}); err != nil {
		t.Fatal(err)
	}
	stdin, err := os.ReadFile(filepath.Join(filepath.Dir(path), "stdin"))
	if err != nil || string(stdin) != "sk-test-SENTINEL-codex\n" {
		t.Errorf("stdin = %q, %v", stdin, err)
	}
	if log := agenttest.Log(t, path); strings.Contains(log, "SENTINEL") || !strings.Contains(log, "argv login --with-api-key") {
		t.Errorf("argv log %q", log)
	}
	if strings.Contains(out.String(), "SENTINEL") {
		t.Errorf("output %q", out.String())
	}
	a.Secret = "env:SQD_TEST_MISSING"
	if err := c.Login(context.Background(), a, agent.Terminal{Out: &out, Err: &out}); err == nil {
		t.Error("an unresolvable reference passed")
	}
}

func TestLogin_WIFHasNoStep(t *testing.T) {
	c, path := fake(t)
	a := profile.Account{Name: "ci", Agent: profile.AgentCodex, Auth: profile.AuthWIF}
	var out bytes.Buffer
	if err := c.Login(context.Background(), a, agent.Terminal{Out: &out, Err: &out}); err != nil || agenttest.Log(t, path) != "" {
		t.Errorf("Login = %v, agent log %q", err, agenttest.Log(t, path))
	}
}

func TestCodex_IsAnAdapter(t *testing.T) {
	var _ agent.Adapter = New(agent.Homes{Dirs: planDirs}, nil, agent.Host{})
}

// Nobody signed in, and a sign-in file that may not be read from here: the answer says nothing.
func TestStatus_HiddenSignIn(t *testing.T) {
	c, _ := fake(t, "STATUS=none")
	c.homes.Dirs.Data = t.TempDir()
	file := filepath.Join(c.homes.Dir(acme), "auth.json")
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
	c.host.Environ = append(c.host.Environ, "STATUS=chatgpt")
	if got, err := c.Status(context.Background(), acme); err != nil || got.Hidden || !got.LoggedIn {
		t.Errorf("signed in all the same: %+v, %v", got, err)
	}
}
