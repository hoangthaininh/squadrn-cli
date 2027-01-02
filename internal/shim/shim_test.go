package shim

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
)

func codeOf(err error) string {
	var e *msg.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return fmt.Sprint(err)
}

func mustRun(t *testing.T, pr process) {
	t.Helper()
	if err := pr.run(); err != nil {
		t.Fatalf("run() = %v", err)
	}
}

// The shim's own two variables are the only difference outside a workspace (INV-1, INV-8).
func assertOnlyGuardChanged(t *testing.T, f *fixture, call *execCall) {
	t.Helper()
	want := maps.Clone(f.env)
	want["PATH"] = f.bin + ":/usr/bin:/bin"
	want["SQUADRN_SHIM_DEPTH"] = "1"
	if !maps.Equal(call.env, want) {
		t.Fatalf("env =\n%v\nwant\n%v", call.env, want)
	}
}

// Step 1.
func TestPlan_DisableRunsTheAgentUnchanged(t *testing.T) {
	f := newFixture(t)
	f.env["SQUADRN_DISABLE"] = "1"
	f.env["ANTHROPIC_API_KEY"] = "kept"
	pr, call := f.process("claude", "work/acme", "-p", "hi")

	mustRun(t, pr)

	if call.path != filepath.Join(f.bin, "claude") || !slices.Equal(call.argv, []string{call.path, "-p", "hi"}) {
		t.Fatalf("exec %s %q", call.path, call.argv)
	}
	assertOnlyGuardChanged(t, f, call)
}

// Step 2: a nested shim counts the hop and does not resolve again, even without a profile.
func TestPlan_DepthIncrementsAndSkipsResolve(t *testing.T) {
	f := newFixture(t)
	if err := os.Remove(f.snapshot()); err != nil {
		t.Fatal(err)
	}
	for in, want := range map[string]string{"1": "2", "2": "3", "junk": "2", "-4": "2"} {
		f.env["SQUADRN_SHIM_DEPTH"] = in
		pr, call := f.process("claude", "work/acme", "x")
		mustRun(t, pr)
		if call.env["SQUADRN_SHIM_DEPTH"] != want || call.env["CLAUDE_CONFIG_DIR"] != "" || len(call.argv) != 2 {
			t.Errorf("depth %s: env depth %q, argv %q", in, call.env["SQUADRN_SHIM_DEPTH"], call.argv)
		}
	}
}

func TestPlan_DepthAboveThreeStops(t *testing.T) {
	f := newFixture(t)
	f.env["SQUADRN_SHIM_DEPTH"] = "3"
	f.env["SQUADRN_WORKSPACE"] = "acme" // a loop stays in its folder
	pr, _ := f.process("claude", "work/acme")

	err := pr.run()

	if codeOf(err) != "internal.unexpected" || !strings.Contains(err.Error(), "called itself 4 times") {
		t.Fatalf("run() = %v", err)
	}
}

func TestPlan_DepthResetsInAnotherWorkspace(t *testing.T) {
	f := newFixture(t)
	acmeDir := filepath.Join(f.dirs.Data, "accounts", "claude", "acme-claude")
	homeDir := filepath.Join(f.dirs.Data, "accounts", "claude", "home-claude")
	// A shell opened from an acme session, then cd to the home workspace.
	f.env["SQUADRN_SHIM_DEPTH"] = "3"
	f.env["SQUADRN_WORKSPACE"] = "acme"
	f.env["CLAUDE_CONFIG_DIR"] = acmeDir
	pr, call := f.process("claude", "code/app")
	mustRun(t, pr)
	if call.env["SQUADRN_SHIM_DEPTH"] != "1" || call.env["SQUADRN_WORKSPACE"] != "home" || call.env["CLAUDE_CONFIG_DIR"] != homeDir {
		t.Fatalf("after cd to home: depth %q, workspace %q, config %q", call.env["SQUADRN_SHIM_DEPTH"], call.env["SQUADRN_WORKSPACE"], call.env["CLAUDE_CONFIG_DIR"])
	}
	// A version manager's shim calling claude again there is nested in the new workspace.
	for k, v := range call.env {
		f.env[k] = v
	}
	f.env["PATH"] = agent.ShimDir(f.dirs) + ":" + f.env["PATH"]
	pr, call = f.process("claude", "code/app")
	mustRun(t, pr)
	if call.env["SQUADRN_SHIM_DEPTH"] != "2" || call.env["CLAUDE_CONFIG_DIR"] != homeDir {
		t.Fatalf("second hop: depth %q, config %q", call.env["SQUADRN_SHIM_DEPTH"], call.env["CLAUDE_CONFIG_DIR"])
	}
}

func TestPlan_DepthKeptOutsideEveryWorkspace(t *testing.T) {
	f := newFixture(t)
	f.env["SQUADRN_SHIM_DEPTH"] = "1"
	f.env["SQUADRN_WORKSPACE"] = "acme"
	// Outside every workspace the inherited workspace stays, so a reset there would repeat at
	// every hop; the depth counts instead and still stops a loop.
	for want := 2; want <= 3; want++ {
		pr, call := f.process("claude", "elsewhere")
		mustRun(t, pr)
		if call.env["SQUADRN_SHIM_DEPTH"] != strconv.Itoa(want) {
			t.Fatalf("hop %d: depth %q", want, call.env["SQUADRN_SHIM_DEPTH"])
		}
		f.env["SQUADRN_SHIM_DEPTH"] = call.env["SQUADRN_SHIM_DEPTH"]
	}
	pr, _ := f.process("claude", "elsewhere")
	if err := pr.run(); codeOf(err) != "internal.unexpected" {
		t.Fatalf("fourth hop outside = %v", err)
	}
}

// Step 3.
func TestPlan_MissingRealBinaryIsDependencyMissing(t *testing.T) {
	f := newFixture(t)
	f.env["PATH"] = agent.ShimDir(f.dirs) + ":/nonexistent"
	pr, _ := f.process("codex", "work/acme")

	err := pr.run()

	var e *msg.Error
	if !errors.As(err, &e) || e.Code != "dependency.missing" || msg.ExitCode(e.Code) != 4 || !strings.HasPrefix(e.Args["install_url"], "https://") {
		t.Fatalf("run() = %v (%v)", err, e)
	}
}

// Step 4 and INV-1: the agent gets the folder of its workspace's account.
func TestPlan_ResolvesTheWorkspaceAccount(t *testing.T) {
	f := newFixture(t)
	for dir, want := range map[string]string{"work/acme/api": "acme-claude", "work/acme-old": "acme-claude", "code/app": "home-claude"} {
		pr, call := f.process("claude", dir)
		mustRun(t, pr)
		if call.env["CLAUDE_CONFIG_DIR"] != f.accountDir(accountNamed(want)) {
			t.Errorf("%s: CLAUDE_CONFIG_DIR = %q, want account %s", dir, call.env["CLAUDE_CONFIG_DIR"], want)
		}
	}
}

func TestPlan_OutsideAnyWorkspaceKeepsTheAccountEnv(t *testing.T) {
	f := newFixture(t)
	f.env["CLAUDE_CONFIG_DIR"] = "/users/own"
	pr, call := f.process("claude", "elsewhere", "-c")

	mustRun(t, pr)

	if !slices.Equal(call.argv, []string{filepath.Join(f.bin, "claude"), "-c"}) {
		t.Fatalf("argv = %q", call.argv)
	}
	assertOnlyGuardChanged(t, f, call)
}

func TestPlan_ProfileProblemsStopTheShim(t *testing.T) {
	f := newFixture(t)
	f.write(f.snapshot(), "schema = 1\n[account.Bad]\n", 0o600)
	pr, _ := f.process("claude", "elsewhere")
	if err := pr.run(); codeOf(err) != "profile.invalid" {
		t.Errorf("broken profile: %v", err)
	}
	// ADR 0037: without the snapshot sync writes, the shim stops even outside workspaces,
	// whatever the profile folder holds; without a profile at all, it says so.
	if err := os.Remove(f.snapshot()); err != nil {
		t.Fatal(err)
	}
	if err := pr.run(); codeOf(err) != "profile.no_snapshot" {
		t.Errorf("no snapshot: %v", err)
	}
	if err := os.Remove(filepath.Join(f.dirs.Config, "profile", "squadrn.toml")); err != nil {
		t.Fatal(err)
	}
	if err := pr.run(); codeOf(err) != "profile.not_found" {
		t.Errorf("missing profile: %v", err)
	}
	f.env["HOME"] = "relative"
	pr, _ = f.process("claude", "elsewhere")
	if err := pr.run(); codeOf(err) != "state.no_home" {
		t.Errorf("relative HOME: %v", err)
	}
}

// Step 5.
func TestPlan_AgentNotAllowedStopsWithExit5(t *testing.T) {
	f := newFixture(t)
	pr, call := f.process("codex", "code/app")

	err := pr.run()

	if codeOf(err) != "workspace.agent_not_allowed" || msg.ExitCode(codeOf(err)) != 5 || call.path != "" {
		t.Fatalf("run() = %v, exec %q", err, call.path)
	}
}

func TestPlan_NotSyncedStops(t *testing.T) {
	f := newFixture(t)
	if err := os.Remove(agent.SettingsFile(f.dirs, "acme")); err != nil {
		t.Fatal(err)
	}
	pr, _ := f.process("claude", "work/acme")

	if err := pr.run(); codeOf(err) != "workspace.not_synced" {
		t.Fatalf("run() = %v", err)
	}
}

func TestPlan_SetsAndUnsetsTheCredentialEnv(t *testing.T) {
	f := newFixture(t)
	for _, k := range []string{"ANTHROPIC_API_KEY", "CLAUDE_CODE_OAUTH_TOKEN", "CODEX_API_KEY", "CODEX_ACCESS_TOKEN", "ANTHROPIC_PROFILE"} {
		f.env[k] = "stray"
	}
	f.env["CLAUDE_CODE_PLUGIN_DIRS"] = "/mine"
	pr, call := f.process("claude", "work/acme")

	mustRun(t, pr)

	for _, k := range []string{"ANTHROPIC_API_KEY", "CLAUDE_CODE_OAUTH_TOKEN", "CODEX_API_KEY", "CODEX_ACCESS_TOKEN", "ANTHROPIC_PROFILE"} {
		if _, ok := call.env[k]; ok {
			t.Errorf("%s is still set", k)
		}
	}
	acct := f.accountDir(accountNamed("acme-claude"))
	want := map[string]string{
		"SQUADRN_WORKSPACE":       "acme",
		"CLAUDE_CONFIG_DIR":       acct,
		"ANTHROPIC_CONFIG_DIR":    filepath.Join(acct, "anthropic"),
		"CLAUDE_CODE_PLUGIN_DIRS": agent.CoreDir(f.dirs, "1.0.0") + ":/mine",
		"CODEX_HOME":              f.accountDir(accountNamed("acme-codex")),
		"PATH":                    f.bin + ":/usr/bin:/bin",
		"SQUADRN_SHIM_DEPTH":      "1",
	}
	for k, v := range want {
		if call.env[k] != v {
			t.Errorf("%s = %q, want %q", k, call.env[k], v)
		}
	}
}

// A session started from another session's command keeps that session's variables only
// when it stays in the same workspace and account.
func TestPlan_UnsetsTheParentSessionOnAnotherAccount(t *testing.T) {
	parent := map[string]string{
		"CLAUDECODE": "1", "CLAUDE_CODE_CHILD_SESSION": "1", "CLAUDE_CODE_SESSION_ID": "s1",
		"CLAUDE_CODE_BRIDGE_SESSION_ID": "session_1", "CLAUDE_CODE_MESSAGING_SOCKET": "/tmp/inbox.sock",
		"CLAUDE_CODE_MESSAGING_TOKEN": "t", "CLAUDE_EFFORT": "high",
	}
	for _, tt := range []struct {
		name, workspace, account, dir string
		kept                          bool
	}{
		{"another account", "acme", "acme-claude", "code/app", false},
		{"another workspace on the same account", "acme", "acme-claude", "work/acme-old", false},
		{"no squadrn parent", "", "", "work/acme", false},
		{"same workspace and account", "acme", "acme-claude", "work/acme/api", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			maps.Copy(f.env, parent)
			f.env["SQUADRN_WORKSPACE"] = tt.workspace
			if tt.account != "" {
				f.env["CLAUDE_CONFIG_DIR"] = f.accountDir(accountNamed(tt.account))
			}
			pr, call := f.process("claude", tt.dir)
			mustRun(t, pr)
			for k, v := range parent {
				got, ok := call.env[k]
				if tt.kept && got != v || !tt.kept && ok {
					t.Errorf("%s = %q (set %v), kept %v", k, got, ok, tt.kept)
				}
			}
		})
	}
}

func TestPlan_InsertsArgsRightAfterTheName(t *testing.T) {
	f := newFixture(t)
	settings := agent.SettingsFile(f.dirs, "acme")
	f.write(filepath.Join(f.dirs.State, CommandsFile), `{"claude": ["newcmd"]}`, 0o600)
	tests := []struct {
		name string
		args []string
		tty  bool
		want []string
	}{
		{"claude", nil, true, []string{"--settings", settings}},
		{"claude", []string{"-p", "fix it", "--model", "x"}, true, []string{"--settings", settings, "--setting-sources", "user", "-p", "fix it", "--model", "x"}},
		{"claude", []string{"fix the tests"}, true, []string{"--settings", settings, "fix the tests"}},
		{"claude", []string{"-p", "hi"}, false, []string{"--settings", settings, "--setting-sources", "user", "-p", "hi"}},
		{"claude", []string{"auth", "status"}, false, []string{"auth", "status"}},
		{"claude", []string{"daemon", "--json"}, true, []string{"daemon", "--json"}},
		{"claude", []string{"--version"}, false, []string{"--version"}},
		// Remote Control wants the settings after its name, and takes no --setting-sources.
		{"claude", []string{"remote-control"}, true, []string{"remote-control", "--settings", settings}},
		{"claude", []string{"remote-control", "--spawn", "worktree"}, false, []string{"remote-control", "--settings", settings, "--spawn", "worktree"}},
		{"claude", []string{"rc", "--name", "x"}, true, []string{"rc", "--settings", settings, "--name", "x"}},
		{"claude", []string{"--remote-control", "x"}, true, []string{"--settings", settings, "--remote-control", "x"}},
		{"claude", []string{"self-hosted-runner", "doctor"}, true, []string{"self-hosted-runner", "doctor"}},
		{"claude", []string{"self-hosted-agent-proxy", "status"}, false, []string{"self-hosted-agent-proxy", "status"}},
		{"claude", []string{"newcmd", "x"}, true, []string{"newcmd", "x"}},
		{"codex", []string{"exec", "fix"}, false, []string{"-c", `model="gpt-6-luna"`, "exec", "fix"}},
		{"codex", []string{"login", "status"}, true, []string{"login", "status"}},
	}
	for _, tt := range tests {
		pr, call := f.process(tt.name, "work/acme", tt.args...)
		pr.StdoutTTY = tt.tty
		mustRun(t, pr)
		if got := call.argv[1:]; !slices.Equal(got, tt.want) {
			t.Errorf("%s %q (tty %v): argv = %q, want %q", tt.name, tt.args, tt.tty, got, tt.want)
		}
	}
}

// The help cache lists every subcommand of codex --help, session commands included; compat's
// session list outranks it, so they keep the workspace's model (ADR 0016).
func TestOpensSession_SessionListOutranksTheCache(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, CommandsFile), []byte(`{"codex":["exec","review","resume","fork","agents","newcmd"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []string{"exec", "review", "resume", "fork", "agents"} {
		if !opensSession("codex", []string{c}, dir) {
			t.Errorf("codex %s opens a session but kept its arguments", c)
		}
	}
	if opensSession("codex", []string{"newcmd"}, dir) {
		t.Error("a cached subcommand compat does not know opened a session")
	}
}

func TestOpensSession_BrokenCacheKeepsCompatOnly(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, CommandsFile), []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !opensSession("claude", []string{"newcmd"}, dir) || opensSession("claude", []string{"auth"}, dir) {
		t.Fatal("a broken cache changed the compat answer")
	}
	if !opensSession("claude", []string{""}, dir) {
		t.Fatal("an empty first argument is a prompt")
	}
}

func TestRun_UnpacksTheCoreAndReportsExecFailure(t *testing.T) {
	f := newFixture(t)
	pr, _ := f.process("claude", "work/acme")
	pr.exec = func(string, []string, []string) error { return os.ErrPermission }

	err := pr.run()

	if codeOf(err) != "state.io_failed" || !strings.HasPrefix(err.Error(), "could not run ") {
		t.Fatalf("run() = %v", err)
	}
	if _, err := os.Stat(filepath.Join(agent.CoreDir(f.dirs, "1.0.0"), "squadrn-core", ".claude-plugin", "plugin.json")); err != nil {
		t.Fatalf("core plugin not unpacked: %v", err)
	}
}

// The core plugin is unpacked for every plan that names it, not only Claude in a workspace.
func TestRun_UnpacksTheCoreWheneverThePlanNamesIt(t *testing.T) {
	core := func(f *fixture) string {
		return filepath.Join(agent.CoreDir(f.dirs, "1.0.0"), "squadrn-core", ".claude-plugin", "plugin.json")
	}
	tests := []struct {
		name, agent, dir, account string
		want                      bool
	}{
		{"codex in a workspace with claude", "codex", "work/acme", "", true},
		{"run --account outside", "claude", "elsewhere", "home-claude", true},
		{"outside every workspace", "claude", "elsewhere", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			pr, _ := f.process(tt.agent, tt.dir)
			pr.Account, pr.Explicit = tt.account, tt.account != ""
			if err := pr.run(); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(core(f)); (err == nil) != tt.want {
				t.Fatalf("core unpacked = %v, want %v", err == nil, tt.want)
			}
		})
	}
}

func accountNamed(name string) profile.Account {
	a := profile.Account{Name: name, Agent: profile.AgentClaude}
	if strings.HasSuffix(name, "-codex") {
		a.Agent = profile.AgentCodex
	}
	return a
}

// sqd run: explicit, so the escape hatches do not apply and outside a workspace it stops,
// unless an account is named.
func TestResolve_ExplicitRun(t *testing.T) {
	f := newFixture(t)
	f.env["SQUADRN_DISABLE"] = "1"
	f.env["SQUADRN_SHIM_DEPTH"] = "3"
	pr, _ := f.process("claude", "work/acme", "-p", "x")
	pr.Explicit = true
	pl, err := Resolve(pr.Request)
	if err != nil || pl.Account != "acme-claude" || pl.Reason != ReasonWorkspace {
		t.Fatalf("run in a workspace = %+v, %v", pl, err)
	}

	pr.Cwd = filepath.Join(f.home, "elsewhere")
	if _, err := Resolve(pr.Request); codeOf(err) != "workspace.not_found" {
		t.Fatalf("run outside = %v", err)
	}

	pr.Account = "home-claude"
	pl, err = Resolve(pr.Request)
	if err != nil || pl.Account != "home-claude" || pl.Workspace.Name != "" || pl.SettingsFile != "" {
		t.Fatalf("run --account outside = %+v, %v", pl, err)
	}
	for _, v := range pl.Vars {
		if v.Name == "SQUADRN_WORKSPACE" && v.Value != nil {
			t.Fatal("SQUADRN_WORKSPACE is set without a workspace")
		}
	}
	if !slices.Equal(pl.Inserted, []string{"--setting-sources", "user"}) { // -p, and no workspace layer to load
		t.Fatalf("inserted = %q", pl.Inserted)
	}

	pr.Cwd = filepath.Join(f.home, "work/acme")
	pl, err = Resolve(pr.Request)
	if err != nil || pl.Account != "home-claude" || pl.Workspace.Name != "acme" {
		t.Fatalf("run --account in a workspace = %+v, %v", pl, err)
	}

	pr.Account = "acme-codex"
	if _, err := Resolve(pr.Request); codeOf(err) != "usage.invalid" {
		t.Fatalf("run claude --account <codex account> = %v", err)
	}
}

func TestResolve_NotAllowedKeepsTheWorkspaceForWhich(t *testing.T) {
	f := newFixture(t)
	pr, _ := f.process("codex", "code/app")
	pl, err := Resolve(pr.Request)
	if codeOf(err) != "workspace.agent_not_allowed" || pl.Workspace.Name != "home" || pl.Reason != ReasonNotAllowed {
		t.Fatalf("Resolve() = %+v, %v", pl, err)
	}
}
