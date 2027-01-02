package hook

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/state"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

const profileBody = `schema = 1
[account.acme-claude]
agent = "claude"
plan  = "max"
auth  = "subscription"
[account.home-claude]
agent = "claude"
plan  = "max"
auth  = "subscription"
[tier.claude.max]
fast = "haiku"
balanced = "sonnet"
deep = "opus"
[workspace.acme]
dir = "~/acme"
claude = "acme-claude"
[workspace.home]
dir = "~/home"
claude = "home-claude"
`

type machine struct {
	home string
	env  map[string]string
}

func newMachine(t *testing.T, profile string) machine {
	t.Helper()
	home := t.TempDir()
	for _, d := range []string{"acme/api", "home", "other"} {
		if err := os.MkdirAll(filepath.Join(home, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	root := filepath.Join(home, "sq")
	path := filepath.Join(root, "config", "profile", "squadrn.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(profile), 0o600); err != nil {
		t.Fatal(err)
	}
	m := machine{home: home, env: map[string]string{"HOME": home, "SQUADRN_HOME": root}}
	onSystem(t, "other") // a gate runs as it is, whatever this machine has
	m.approve(t, profile)
	return m
}

// onSystem makes the gate behave as on the system goos.
func onSystem(t *testing.T, goos string) {
	t.Helper()
	old := gateOS
	gateOS = goos
	t.Cleanup(func() { gateOS = old })
}

// approve writes body as the approved snapshot hooks read, as sync does (ADR 0037).
func (m machine) approve(t *testing.T, body string) {
	t.Helper()
	dirs := xdg.DirsFor(m.home, m.getenv)
	path := state.SnapshotPath(dirs.State, filepath.Join(dirs.Config, "profile"))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (m machine) getenv(k string) string { return m.env[k] }

func (m machine) main(t *testing.T, name string, in any) (int, string, string) {
	t.Helper()
	var stdin []byte
	switch v := in.(type) {
	case string:
		stdin = []byte(v)
	default:
		var err error
		if stdin, err = json.Marshal(v); err != nil {
			t.Fatal(err)
		}
	}
	var out, errOut bytes.Buffer
	code := Main(context.Background(), name, bytes.NewReader(stdin), &out, &errOut, m.getenv)
	return code, out.String(), errOut.String()
}

func prompt(cwd string) Input {
	return Input{HookEventName: "UserPromptSubmit", Cwd: cwd}
}

func TestGuardWorkspace(t *testing.T) {
	m := newMachine(t, profileBody)
	api := filepath.Join(m.home, "acme", "api")
	acme := accountDir(m, "acme-claude")
	tests := []struct {
		name, cwd, workspace, config string
		want                         int
		reason                       string
	}{
		{"same workspace", api, "acme", acme, ExitAllow, ""},
		{"outside every workspace", filepath.Join(m.home, "other"), "home", "", ExitAllow, ""},
		{"no cwd, hook outside every workspace", "", "home", "", ExitAllow, ""},
		{"other workspace", api, "home", acme, ExitBlock, `belongs to workspace "acme", this session runs for "home"`},
		{"default account", filepath.Join(m.home, "home"), "", "", ExitBlock, `this session runs for "~/.claude"`},
		// SQUADRN_WORKSPACE is only a claim: the account must own the folder too.
		{"workspace named with another account", filepath.Join(m.home, "home"), "home", acme, ExitBlock, `this session runs for "acme-claude"`},
		{"workspace named on the default account", api, "acme", "", ExitBlock, `this session runs for "~/.claude"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m.env["SQUADRN_WORKSPACE"] = tt.workspace
			m.env["CLAUDE_CONFIG_DIR"] = tt.config
			code, stdout, stderr := m.main(t, GuardWorkspace, prompt(tt.cwd))
			if code != tt.want {
				t.Fatalf("exit = %d, want %d; stderr %q", code, tt.want, stderr)
			}
			if stdout != "" {
				t.Errorf("stdout = %q", stdout)
			}
			if tt.reason == "" {
				if stderr != "" {
					t.Errorf("stderr on allow = %q", stderr)
				}
				return
			}
			for _, want := range []string{"error: ", tt.reason, "\n  A session keeps", "\n  Run: cd "} {
				if !strings.Contains(stderr, want) {
					t.Errorf("stderr misses %q:\n%s", want, stderr)
				}
			}
		})
	}
}

func accountDir(m machine, name string) string {
	return filepath.Join(m.env["SQUADRN_HOME"], "data", "accounts", "claude", name)
}

// An event without cwd is checked against the folder the hook runs in; one that cannot be
// told blocks.
func TestGuardWorkspace_NoCwdFallsBackToTheHookFolder(t *testing.T) {
	m := newMachine(t, profileBody)
	m.env["SQUADRN_WORKSPACE"] = "home"
	m.env["CLAUDE_CONFIG_DIR"] = accountDir(m, "home-claude")
	api := filepath.Join(m.home, "acme", "api")
	t.Cleanup(func() { getwd = os.Getwd })
	getwd = func() (string, error) { return api, nil }
	if code, _, stderr := m.main(t, GuardWorkspace, prompt("")); code != ExitBlock || !strings.Contains(stderr, `belongs to workspace "acme"`) {
		t.Fatalf("hook folder in another workspace: exit %d, stderr %q", code, stderr)
	}
	getwd = func() (string, error) { return "", os.ErrNotExist }
	if code, _, stderr := m.main(t, GuardWorkspace, prompt("")); code != ExitBlock || !strings.Contains(stderr, "could not tell which folder") {
		t.Fatalf("unknown folder: exit %d, stderr %q", code, stderr)
	}
	getwd = func() (string, error) { return filepath.Join(m.home, "home"), nil }
	if code, _, stderr := m.main(t, GuardWorkspace, prompt("")); code != ExitAllow {
		t.Fatalf("hook folder in the session's workspace: exit %d, stderr %q", code, stderr)
	}
}

func TestGuardWorkspace_AccountOwnsTheDirectory(t *testing.T) {
	m := newMachine(t, profileBody)
	m.env["CLAUDE_CONFIG_DIR"] = filepath.Join(m.env["SQUADRN_HOME"], "data", "accounts", "claude", "acme-claude")
	if code, _, stderr := m.main(t, GuardWorkspace, prompt(filepath.Join(m.home, "acme"))); code != ExitAllow {
		t.Fatalf("owner account blocked: %s", stderr)
	}
	if code, _, _ := m.main(t, GuardWorkspace, prompt(filepath.Join(m.home, "home"))); code != ExitBlock {
		t.Fatalf("other workspace with the acme account = %d", code)
	}
}

func TestGuardWorkspace_FailsClosed(t *testing.T) {
	m := newMachine(t, "schema = 1\n[workspace.broken\n")
	m.env["SQUADRN_WORKSPACE"] = "acme"
	code, _, stderr := m.main(t, GuardWorkspace, prompt(m.home))
	if code != ExitBlock || !strings.HasPrefix(stderr, "error: ") {
		t.Fatalf("broken profile: exit %d, stderr %q", code, stderr)
	}
	m.env["HOME"] = ""
	if code, _, stderr := m.main(t, GuardWorkspace, prompt(m.home)); code != ExitBlock || stderr == "" {
		t.Fatalf("no home: exit %d, stderr %q", code, stderr)
	}
}

// Input a hook cannot read follows the hook's panic policy: guard-workspace fails closed,
// guard-bash and the gate let the event pass. Input too large to read is the exception for
// guard-bash, which blocks it as it blocks a command too long to check.
func TestMain_UnreadableInputFollowsPanicPolicy(t *testing.T) {
	m := newMachine(t, profileBody)
	m.env["SQUADRN_WORKSPACE"] = "home"
	api := filepath.Join(m.home, "acme", "api")
	blocked, _ := json.Marshal(prompt(api))
	for name, in := range map[string]string{
		"not json":  "{",
		"too large": string(blocked) + strings.Repeat(" ", MaxInput),
		"array":     `[1]`,
		"null":      `null`,
	} {
		code, _, stderr := m.main(t, GuardWorkspace, in)
		if code != ExitBlock || !strings.Contains(stderr, "guard-workspace could not read its input from Claude Code") {
			t.Errorf("guard-workspace, %s: exit %d, stderr %q", name, code, stderr)
		}
		for _, hook := range []string{GuardBash, GateTypecheck} {
			if hook == GuardBash && name == "too large" {
				code, stdout, stderr := m.main(t, hook, in)
				if code != ExitBlock || stdout != "" || !strings.Contains(stderr, "larger than 1 MiB") {
					t.Errorf("%s, %s: exit %d, stdout %q, stderr %q", hook, name, code, stdout, stderr)
				}
				continue
			}
			if code, stdout, stderr := m.main(t, hook, in); code != ExitAllow || stdout != "" || stderr != "" {
				t.Errorf("%s, %s: exit %d, stdout %q, stderr %q", hook, name, code, stdout, stderr)
			}
		}
	}
	if code, _, stderr := m.main(t, GuardWorkspace, `{"cwd": 42}`); code != ExitAllow || stderr != "" {
		t.Errorf("a field of the wrong type: exit %d, stderr %q", code, stderr)
	}
	odd := fmt.Sprintf(`{"cwd":%q,"tool_input":"text","stop_hook_active":null,"session_id":7}`, api)
	if code, _, _ := m.main(t, GuardWorkspace, odd); code != ExitBlock {
		t.Errorf("a mismatched field the hook does not use skips the check: exit %d", code)
	}
	if code, _, _ := m.main(t, GuardWorkspace, string(blocked)+strings.Repeat(" ", MaxInput-len(blocked))); code != ExitBlock {
		t.Errorf("input of exactly MaxInput bytes is not checked: exit %d", code)
	}
}

func TestRun_UnknownHookBlocks(t *testing.T) {
	m := newMachine(t, profileBody)
	r := Run(context.Background(), "guard-nothing", prompt(m.home), m.getenv)
	if r.Exit != ExitBlock || !strings.Contains(r.Stderr, `unknown hook "guard-nothing"`) {
		t.Fatalf("unknown hook = %+v", r)
	}
}

func TestBlock_NotAMessage(t *testing.T) {
	r := block(os.ErrPermission)
	if r.Exit != ExitBlock || !strings.Contains(r.Stderr, "permission denied") {
		t.Fatalf("block(plain error) = %+v", r)
	}
}

func FuzzHookInput(f *testing.F) {
	f.Add([]byte(`{"hook_event_name":"UserPromptSubmit","cwd":"/tmp"}`))
	f.Add([]byte(`{"cwd":"\u0000\u202e"}`))
	f.Add([]byte(`{"tool_input":{"command":[1,{"a":null}]}}`))
	f.Add([]byte(`{"tool_name":"Bash","tool_input":{"command":"sudo rm -rf ~"}}`))
	f.Add([]byte(`{"hook_event_name":"Stop","cwd":"/","stop_hook_active":"yes"}`))
	home := f.TempDir()
	getenv := func(k string) string {
		return map[string]string{"HOME": home, "SQUADRN_HOME": filepath.Join(home, "sq"), "SQUADRN_WORKSPACE": "acme"}[k]
	}
	f.Setenv("PATH", "") // a gate found by lockfile cannot start a real program
	f.Fuzz(func(t *testing.T, data []byte) {
		for _, name := range []string{GuardWorkspace, GuardBash, GateTypecheck} {
			var out, errOut bytes.Buffer
			code := Main(context.Background(), name, bytes.NewReader(data), &out, &errOut, getenv)
			if code != ExitAllow && code != ExitBlock {
				t.Fatalf("%s: exit %d", name, code)
			}
			if code == ExitBlock && errOut.Len() == 0 {
				t.Fatalf("%s: blocked without a reason", name)
			}
			if out.Len() > 0 && !json.Valid(out.Bytes()) {
				t.Fatalf("%s: stdout is not JSON: %q", name, out.String())
			}
		}
	})
}

func TestGuardWorkspace_DeadlineAndPanicBlockWithAReason(t *testing.T) {
	t.Cleanup(func() { checkWorkspace = guardWorkspace })
	checkWorkspace = func(Input, func(string) string) Result { panic("boom") }
	m := newMachine(t, profileBody)
	code, _, stderr := m.main(t, GuardWorkspace, prompt(m.home))
	if code != ExitBlock || !strings.Contains(stderr, "guard-workspace failed unexpectedly") {
		t.Fatalf("panic: exit %d, stderr %q", code, stderr)
	}

	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	checkWorkspace = func(Input, func(string) string) Result { <-release; return Result{Exit: ExitAllow} }
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := Run(ctx, GuardWorkspace, prompt(m.home), m.getenv)
	if r.Exit != ExitBlock || !strings.Contains(r.Stderr, "guard-workspace took too long to check") {
		t.Fatalf("deadline: %+v", r)
	}
}
