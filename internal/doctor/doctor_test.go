package doctor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/compat"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/shim"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
	"github.com/hoangthaininh/squadrn-cli/internal/usage"
	"github.com/hoangthaininh/squadrn-cli/internal/workspace"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// fakeClaude answers like Claude Code 2.1.337 for the commands doctor runs. CLAUDE_* knobs
// in its environment, set through the Host's Environ, change each answer.
const fakeClaude = `case "$1 $2" in
"--version ") echo "${CLAUDE_VERSION:-2.1.337} (Claude Code)" ;;
"auth status")
  [ -n "$CLAUDE_SLEEP" ] && sleep "$CLAUDE_SLEEP"
  dir=${CLAUDE_REPORTED_DIR:-$CLAUDE_CONFIG_DIR}
  method=${CLAUDE_METHOD:-claude.ai}
  case "$CLAUDE_CONFIG_DIR" in */ci-claude) method=api_key_helper ;; esac
  [ -n "$CLAUDE_SIGNED_OUT" ] && case "$CLAUDE_CONFIG_DIR" in */"$CLAUDE_SIGNED_OUT") method=none ;; esac
  [ "$method" = none ] && { printf '{"loggedIn": false, "authMethod": "none", "configDirectory": "%s"}\n' "$dir"; exit 1; }
  printf '{"loggedIn": true, "authMethod": "%s", "email": "%s", "orgName": "Acme Inc.", "configDirectory": "%s", "loginExpiresAt": "%s", "subscriptionType": "%s", "apiKeySource": "sk-ant-leak-me"}\n' \
    "$method" "${CLAUDE_EMAIL:-dev@acme.com}" "$dir" "${CLAUDE_EXPIRES:-2099-01-01T00:00:00Z}" "${CLAUDE_PLAN:-team}" ;;
"plugin list")
  loaded='[{"id": "squadrn-core@inline", "enabled": true}]'
  printf '%s\n' "${CLAUDE_PLUGINS:-$loaded}" ;;
*) exit 9 ;;
esac`

// fakeCodex answers like codex-cli 0.171.0: login status on stderr, part of a key after it.
const fakeCodex = `case "$1 $2" in
"--version ") echo "codex-cli ${CODEX_VERSION:-0.171.0}" ;;
"login status") echo "${CODEX_STATUS:-Logged in using ChatGPT}" >&2; [ "$CODEX_STATUS" = "Not logged in" ] && exit 1; exit 0 ;;
*) exit 9 ;;
esac`

const fixtureProfile = `schema = 1

[account.acme-claude]
agent = "claude"
plan = "team"
auth = "subscription"
identity = "dev@acme.com"

[account.acme-codex]
agent = "codex"
auth = "subscription"

[account.ci-claude]
agent = "claude"
plan = "api"
auth = "api-key"
secret = "env:ACME_CI_KEY"

[workspace.acme]
dir = "~/work/acme"
claude = "acme-claude"
codex = "acme-codex"
client = "Acme Inc."

[tier.claude.team]
fast = "haiku"
balanced = "sonnet"
deep = "opus"

[tier.claude.api]
fast = "haiku"
balanced = "sonnet"
deep = "opus"

[tier.codex]
fast = "gpt-6-luna"
balanced = "gpt-6.2-sol"
deep = "gpt-6.2-sol"

[workspace.ci]
dir = "~/work/ci"
claude = "ci-claude"
`

// shared holds the programs the checks run, made once: macOS scans each new executable on
// its first run, which costs up to a second per file and would blur every timing.
var shared string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "doctor")
	if err != nil {
		panic(err)
	}
	shared = dir
	for name, body := range map[string]string{
		"squadrn": "exit ${LAUNCH_EXIT:-0}",
		"git":     "echo 'git version 2.47.1'",
		"claude":  "LOG=/dev/null\n" + fakeClaude,
		"codex":   "LOG=/dev/null\n" + fakeCodex,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil { //nolint:gosec // test programs
			panic(err)
		}
	}
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

type fixture struct {
	d       Deps
	env     map[string]string
	environ []string
	home    string
	bin     string
}

// newFixture is a healthy machine after sqd sync: every check passes.
func newFixture(t *testing.T) *fixture {
	t.Helper()
	home := t.TempDir()
	f := &fixture{home: home, env: map[string]string{"HOME": home, "ACME_CI_KEY": "sk-ci-value"}}
	getenv := func(k string) string { return f.env[k] }
	dirs := xdg.DirsFor(home, getenv)
	f.bin = filepath.Join(home, "bin")
	write := func(path, content string, mode os.FileMode) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), mode); err != nil {
			t.Fatal(err)
		}
	}
	self := filepath.Join(shared, "squadrn")
	must(t, os.MkdirAll(f.bin, 0o700))
	for _, ws := range []string{"acme", "ci"} {
		must(t, os.MkdirAll(filepath.Join(home, "work", ws), 0o700))
	}
	shims := agent.ShimDir(dirs)
	for _, name := range []string{"claude", "codex"} {
		write(filepath.Join(shims, name), "#!/bin/sh\n", 0o700)
	}
	f.env["PATH"] = shims + ":" + f.bin + ":" + shared
	claudePath, codexPath := filepath.Join(shared, "claude"), filepath.Join(shared, "codex")
	write(filepath.Join(home, ".config", "squadrn", "profile", "squadrn.toml"), fixtureProfile, 0o600)
	write(filepath.Join(dirs.Data, xdg.AnchorFile), string(xdg.AnchorFor(home, dirs).Marshal()), 0o600)
	write(state.SnapshotPath(dirs.State, filepath.Join(home, ".config", "squadrn", "profile")), fixtureProfile, 0o600)
	m, err := workspace.Load(dirs, home, getenv, "1.0.0")
	if ve := (*profile.ValidationError)(nil); errors.As(err, &ve) {
		t.Fatalf("%+v", ve.Problems)
	}
	if err != nil {
		t.Fatal(err)
	}
	f.environ = []string{"PATH=/usr/bin:/bin"}
	m.Host = agent.Host{Home: home, Binary: self, Find: func(name string) (string, error) {
		if name == "claude" {
			return claudePath, nil
		}
		if name == "codex" {
			return codexPath, nil
		}
		return "", os.ErrNotExist
	}}
	for _, name := range []string{"acme-claude", "ci-claude"} {
		dir := agent.Homes{Dirs: dirs}.Dir(m.Profile.Accounts[name])
		settings := map[string]any{
			"processWrapper":   self + " internal launch",
			"claudeMdExcludes": []string{filepath.Join(home, ".claude", "CLAUDE.md"), filepath.Join(home, ".claude", "rules") + "/**"},
			"statusLine":       map[string]string{"type": "command", "command": self + " statusline"},
		}
		b, _ := json.Marshal(settings)
		write(filepath.Join(dir, "settings.json"), string(b), 0o600)
		if err := os.Symlink(filepath.Join(home, ".claude", "ide"), filepath.Join(dir, "ide")); err != nil {
			t.Fatal(err)
		}
	}
	for _, ws := range []string{"acme", "ci"} {
		write(agent.SettingsFile(dirs, ws), "{}\n", 0o600)
	}
	write(filepath.Join(agent.Homes{Dirs: dirs}.Dir(m.Profile.Accounts["acme-codex"]), "config.toml"), "model = \"gpt\"\n", 0o600)
	files, err := shim.PluginFiles(self)
	if err != nil {
		t.Fatal(err)
	}
	if err := shim.WriteCore(dirs, "1.0.0", files); err != nil {
		t.Fatal(err)
	}
	f.d = Deps{Machine: &m, Dirs: dirs, Home: home, Getenv: getenv, GOOS: "darwin", Version: "1.0.0", Self: self,
		ManagedDir: filepath.Join(home, "managed"), Timeout: 10 * time.Second, Now: time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)}
	return f
}

// run sets the fake agents' knobs and runs every check.
func (f *fixture) run(t *testing.T, knobs ...string) []Check {
	t.Helper()
	if f.d.Machine != nil {
		f.d.Machine.Host.Environ = append(slices.Clone(f.environ), knobs...)
	}
	return Run(context.Background(), f.d)
}

func dump(checks []Check) string {
	var b strings.Builder
	for _, c := range checks {
		b.WriteString(c.Scope + " | " + c.Level + " | " + c.Area + " | " + c.Message + " | " + c.Code + "\n")
	}
	return b.String()
}

func TestRun_HealthyMachinePasses(t *testing.T) {
	f := newFixture(t)
	checks := f.run(t)
	if Failed(checks) {
		t.Fatalf("a healthy machine has problems:\n%s", dump(checks))
	}
	want := []string{
		"machine | ok | git | found 2.47.1",
		"machine | ok | shim | claude and codex resolve to ~/.local/share/squadrn/shims",
		"machine | ok | claude | version 2.1.337 (tested range ",
		"machine | ok | codex | version 0.171.0 (tested range ",
		"workspace acme | ok | claude | account acme-claude, signed in with a claude.ai subscription",
		"workspace acme | ok | plugin | squadrn-core 1.0.0 loaded, hooks point to " + filepath.Join(shared, "squadrn"),
		"workspace acme | ok | codex | account acme-codex, signed in with ChatGPT",
		"workspace ci | ok | claude | account ci-claude, signed in with an API key",
	}
	got := dump(checks)
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Errorf("missing %q in\n%s", w, got)
		}
	}
	// The order is fixed: machine, then workspaces by name.
	if checks[0].Scope != "machine" || checks[len(checks)-1].Scope != "workspace ci" {
		t.Errorf("order:\n%s", got)
	}
	if strings.Contains(got, "sk-") {
		t.Errorf("a secret value reached the output:\n%s", got)
	}
}

// A newer release below the ceiling is an info line, not a problem (ADR 0032).
func TestRun_AcceptedVersionIsInfo(t *testing.T) {
	f := newFixture(t)
	claude, _ := compat.For("claude")
	hi, _ := compat.ParseVersion(claude.MaxVersion)
	newer := fmt.Sprintf("%d.%d.%d", hi.Major, hi.Minor, hi.Patch+1)
	checks := f.run(t, "CLAUDE_VERSION="+newer)
	if Failed(checks) {
		t.Fatalf("an accepted version is a problem:\n%s", dump(checks))
	}
	for _, c := range checks {
		if c.Level == LevelWarn || c.Level == LevelFail {
			t.Errorf("unexpected problem %s: %s", c.Code, c.Message)
		}
	}
	want := fmt.Sprintf("machine | info | claude | version %s (tested up to %s, accepted below %s)", newer, claude.MaxVersion, claude.Ceiling)
	if got := dump(checks); !strings.Contains(got, want) {
		t.Errorf("missing %q in\n%s", want, got)
	}
}

func TestRun_FindsEachProblem(t *testing.T) {
	cases := []struct {
		name  string
		setup func(t *testing.T, f *fixture)
		knobs []string
		code  string
		level string
		text  string
	}{
		{name: "signed out", knobs: []string{"CLAUDE_METHOD=none"}, code: "auth.signed_out", level: LevelFail, text: "acme-claude is not signed in"},
		{name: "method", knobs: []string{"CLAUDE_METHOD=api_key"}, code: "auth.mismatch", level: LevelFail, text: "acme-claude is signed in with an API key, profile says subscription"},
		{name: "unknown method", knobs: []string{"CLAUDE_METHOD=third_party"}, code: "auth.mismatch", level: LevelFail, text: "with another method"},
		{name: "identity", knobs: []string{"CLAUDE_EMAIL=me@gmail.com"}, code: "auth.identity_mismatch", level: LevelFail, text: "signed in as me@gmail.com"},
		{name: "config dir", knobs: []string{"CLAUDE_REPORTED_DIR=/home/other/.claude"}, code: "auth.wrong_config_dir", level: LevelFail, text: "claude reads /home/other/.claude"},
		{name: "expiring", knobs: []string{"CLAUDE_EXPIRES=2026-12-12T00:00:00Z"}, code: "auth.expiring", level: LevelWarn, text: "ends on 2026-12-12"},
		{name: "plan", knobs: []string{"CLAUDE_PLAN=max"}, code: "auth.plan_mismatch", level: LevelWarn, text: "acme-claude is on the max plan, profile says team"},
		{name: "plugin", knobs: []string{`CLAUDE_PLUGINS=[{"id": "squadrn-core@inline", "enabled": false}]`}, code: "plugin.not_loaded", level: LevelFail},
		{name: "untested", knobs: []string{"CODEX_VERSION=0.999.0"}, code: "agent.version_untested", level: LevelWarn, text: "version 0.999.0 (tested range"},
		{name: "at ceiling", knobs: []string{"CLAUDE_VERSION=2.2.0"}, code: "agent.version_untested", level: LevelWarn, text: "version 2.2.0 (tested range"},
		{name: "older", knobs: []string{"CLAUDE_VERSION=2.1.200"}, code: "agent.version_unsupported", level: LevelWarn, text: "version 2.1.200 (tested range"},
		{name: "unreadable", knobs: []string{"CLAUDE_VERSION=beta"}, code: "agent.version_unreadable", level: LevelWarn, text: "could not read the claude version"},
		{name: "codex signed out", knobs: []string{"CODEX_STATUS=Not logged in"}, code: "auth.signed_out", level: LevelFail, text: "acme-codex"},
		{name: "launcher fails", knobs: []string{"LAUNCH_EXIT=4"}, code: "launch.wrapper_invalid", level: LevelFail, text: "exited with status 4"},
		{name: "timeout", setup: func(_ *testing.T, f *fixture) { f.d.Timeout = time.Second }, knobs: []string{"CLAUDE_SLEEP=5"}, code: "agent.timeout", level: LevelWarn, text: "claude auth status gave no answer"},
		{name: "shim", setup: func(_ *testing.T, f *fixture) {
			f.env["PATH"] = f.bin + ":" + f.env["PATH"]
			mustWrite(t, filepath.Join(f.bin, "claude"), "#!/bin/sh\n")
		}, code: "shim.not_first", level: LevelFail, text: "claude on PATH is ~/bin/claude"},
		{name: "secret", setup: func(_ *testing.T, f *fixture) { delete(f.env, "ACME_CI_KEY") }, code: "secret.unresolved", level: LevelFail, text: "env:ACME_CI_KEY not found"},
		{name: "env var", setup: func(_ *testing.T, f *fixture) { f.env["ANTHROPIC_API_KEY"] = "sk-shell" }, code: "env.credential_override", level: LevelWarn, text: "ANTHROPIC_API_KEY is set"},
		{name: "anthropic profile", setup: func(t *testing.T, f *fixture) {
			mustWrite(t, filepath.Join(f.home, ".config", "anthropic", "configs", "default.json"), "{}")
		}, code: "auth.shared_profile", level: LevelWarn},
		{name: "instructions", setup: func(t *testing.T, f *fixture) {
			mustWrite(t, filepath.Join(f.home, ".claude", "CLAUDE.md"), "me")
			mustWrite(t, filepath.Join(agent.Homes{Dirs: f.d.Dirs}.Dir(f.d.Machine.Profile.Accounts["ci-claude"]), "settings.json"),
				`{"processWrapper": "`+filepath.Join(shared, "squadrn")+` internal launch"}`)
		}, code: "instructions.not_excluded", level: LevelWarn, text: "~/.claude/CLAUDE.md is not in claudeMdExcludes of account ci-claude"},
		{name: "wrapper", setup: func(t *testing.T, f *fixture) {
			mustWrite(t, filepath.Join(agent.Homes{Dirs: f.d.Dirs}.Dir(f.d.Machine.Profile.Accounts["ci-claude"]), "settings.json"),
				`{"processWrapper": "/opt/corp/launch", "claudeMdExcludes": []}`)
		}, code: "launch.wrapper_invalid", level: LevelFail, text: "processWrapper runs /opt/corp/launch"},
		{name: "settings missing", setup: func(t *testing.T, f *fixture) {
			must(t, os.Remove(filepath.Join(agent.Homes{Dirs: f.d.Dirs}.Dir(f.d.Machine.Profile.Accounts["ci-claude"]), "settings.json")))
		}, code: "workspace.not_synced", level: LevelFail, text: "workspace \"ci\" is not set up"},
		{name: "settings invalid", setup: func(t *testing.T, f *fixture) {
			mustWrite(t, filepath.Join(agent.Homes{Dirs: f.d.Dirs}.Dir(f.d.Machine.Profile.Accounts["ci-claude"]), "settings.json"), "{not json")
		}, code: "config.invalid", level: LevelFail, text: "it is not valid JSON"},
		{name: "ide", setup: func(t *testing.T, f *fixture) {
			must(t, os.Remove(filepath.Join(agent.Homes{Dirs: f.d.Dirs}.Dir(f.d.Machine.Profile.Accounts["acme-claude"]), "ide")))
		}, code: "workspace.not_synced", level: LevelWarn},
		{name: "not synced", setup: func(t *testing.T, f *fixture) {
			must(t, os.RemoveAll(agent.Homes{Dirs: f.d.Dirs}.Dir(f.d.Machine.Profile.Accounts["acme-codex"])))
		}, code: "workspace.not_synced", level: LevelFail},
		{name: "not synced once", setup: func(t *testing.T, f *fixture) {
			must(t, os.Remove(filepath.Join(agent.Homes{Dirs: f.d.Dirs}.Dir(f.d.Machine.Profile.Accounts["acme-claude"]), "ide")))
			must(t, os.Remove(filepath.Join(agent.Homes{Dirs: f.d.Dirs}.Dir(f.d.Machine.Profile.Accounts["acme-codex"]), "config.toml")))
			must(t, os.Remove(filepath.Join(agent.Homes{Dirs: f.d.Dirs}.Dir(f.d.Machine.Profile.Accounts["acme-claude"]), "settings.json")))
		}, code: "workspace.not_synced", level: LevelFail, text: `workspace "acme" is not set up`},
		{name: "dir missing", setup: func(t *testing.T, f *fixture) {
			must(t, os.RemoveAll(filepath.Join(f.home, "work", "ci")))
		}, code: "workspace.dir_missing", level: LevelWarn, text: `folder ~/work/ci of workspace "ci" does not exist`},
		{name: "gate missing", setup: func(_ *testing.T, f *fixture) {
			ws := f.d.Machine.Profile.Workspaces["acme"]
			ws.Gate.Command = "no-such-checker --strict"
			f.d.Machine.Profile.Workspaces["acme"] = ws
		}, code: "workspace.gate_missing", level: LevelWarn, text: `gate command no-such-checker of workspace "acme" is not on PATH`},
		{name: "refused account", setup: func(t *testing.T, f *fixture) {
			if err := usage.NewStore(f.d.Dirs.State).MarkRefused("acme-claude", usage.RefusedOrganization, f.d.Now); err != nil {
				t.Fatal(err)
			}
		}, code: "auth.refused", level: LevelWarn, text: "acme-claude is refused by Claude Code: plan ended or no seat"},
		{name: "refused sign-in", setup: func(t *testing.T, f *fixture) {
			if err := usage.NewStore(f.d.Dirs.State).MarkRefused("acme-claude", usage.RefusedSignIn, f.d.Now); err != nil {
				t.Fatal(err)
			}
		}, code: "auth.sign_in_refused", level: LevelWarn, text: "acme-claude is refused by Claude Code: its sign-in"},
		{name: "gate without bwrap", setup: func(_ *testing.T, f *fixture) {
			f.d.GOOS = "linux"
			ws := f.d.Machine.Profile.Workspaces["acme"]
			ws.Gate = profile.Gate{Command: "true", Sandbox: true}
			f.d.Machine.Profile.Workspaces["acme"] = ws
		}, code: "workspace.gate_no_sandbox", level: LevelWarn, text: `the gate of workspace "acme" cannot run without bwrap`},
		{name: "codex config", setup: func(t *testing.T, f *fixture) {
			mustWrite(t, filepath.Join(agent.Homes{Dirs: f.d.Dirs}.Dir(f.d.Machine.Profile.Accounts["acme-codex"]), "config.toml"), "model = \n")
		}, code: "config.invalid", level: LevelFail, text: "it is not valid TOML"},
		{name: "hooks", setup: func(t *testing.T, f *fixture) {
			files, _ := shim.PluginFiles("/opt/gone/squadrn")
			must(t, shim.WriteCore(f.d.Dirs, "1.0.0", files))
		}, code: "hook.binary_invalid", level: LevelFail, text: "run /opt/gone/squadrn"},
		{name: "core", setup: func(t *testing.T, f *fixture) { must(t, os.RemoveAll(agent.CoreDir(f.d.Dirs, "1.0.0"))) }, code: "state.core_missing", level: LevelWarn, text: "are not unpacked yet"},
		{name: "core changed", setup: func(t *testing.T, f *fixture) {
			mustWrite(t, filepath.Join(agent.CoreDir(f.d.Dirs, "1.0.0"), "extra.md"), "x")
		}, code: "state.core_missing", level: LevelWarn, text: "are missing or out of date"},
		{name: "shim missing", setup: func(_ *testing.T, f *fixture) {
			f.env["PATH"] = strings.Join(slices.DeleteFunc(strings.Split(f.env["PATH"], ":"), func(dir string) bool {
				_, err := os.Stat(filepath.Join(dir, "claude"))
				return err == nil
			}), ":")
		}, code: "shim.missing", level: LevelFail, text: "no claude on PATH"},
		{name: "own binary", setup: func(_ *testing.T, f *fixture) {
			f.d.Machine, f.d.HostErr = nil, errors.New("no executable")
		}, code: "internal.unexpected", level: LevelFail, text: "account checks were skipped"},
		{name: "sqd", setup: func(t *testing.T, f *fixture) { mustWrite(t, filepath.Join(f.bin, "sqd"), "#!/bin/sh\n") }, code: "install.name_conflict", level: LevelWarn},
		{name: "git", setup: func(_ *testing.T, f *fixture) { f.env["PATH"] = strings.TrimSuffix(f.env["PATH"], ":"+shared) }, code: "dependency.missing", level: LevelWarn, text: "git is not installed"},
		{name: "linux sandbox", setup: func(_ *testing.T, f *fixture) { f.d.GOOS = "linux" }, code: "dependency.sandbox_missing", level: LevelFail, text: "bwrap and socat not installed, which Claude Code's sandbox needs"},
		{name: "linux refuses the sandbox", setup: func(t *testing.T, f *fixture) {
			f.d.GOOS = "linux"
			for name, body := range map[string]string{"bwrap": "exit 1", "socat": "exit 0", "true": "exit 0"} {
				must(t, os.WriteFile(filepath.Join(f.bin, name), []byte("#!/bin/sh\n"+body+"\n"), 0o700)) //nolint:gosec // stand-ins
			}
		}, code: "dependency.sandbox_blocked", level: LevelFail, text: "this Linux does not let Claude Code's sandbox start"},
		{name: "code mode", setup: func(_ *testing.T, f *fixture) {
			ws := f.d.Machine.Profile.Workspaces["acme"]
			ws.Agent.CodeMode = true
			f.d.Machine.Profile.Workspaces["acme"] = ws
		}, knobs: []string{"CLAUDE_VERSION=2.1.300"}, code: "agent.version_too_old", level: LevelFail, text: "claude 2.1.300 is older than 2.1.323, which Code Mode needs"},
		{name: "advisor", setup: func(_ *testing.T, f *fixture) {
			ws := f.d.Machine.Profile.Workspaces["acme"]
			ws.Agent.Advisor = "opus"
			f.d.Machine.Profile.Workspaces["acme"] = ws
		}, code: "workspace.advisor_deprecated", level: LevelWarn, text: `workspace "acme" sets an advisor, which Claude Code turns off from January 5, 2027`},
		{name: "wif", setup: func(_ *testing.T, f *fixture) {
			a := f.d.Machine.Profile.Accounts["ci-claude"]
			a.Auth, a.Secret = profile.AuthWIF, ""
			f.d.Machine.Profile.Accounts["ci-claude"] = a
		}, code: "auth.wif_incomplete", level: LevelFail, text: "ci-claude lacks ANTHROPIC_FEDERATION_RULE_ID"},
		{name: "profile", setup: func(_ *testing.T, f *fixture) {
			f.d.Machine, f.d.ProfileErr = nil, os.ErrNotExist
		}, code: "internal.unexpected", level: LevelFail},
		{name: "profile problems", setup: func(_ *testing.T, f *fixture) {
			f.d.Machine, f.d.ProfileErr = nil, &profile.ValidationError{Problems: []profile.Problem{{Path: "account.x.plan", Message: "must be pro"}}}
		}, code: "profile.invalid", level: LevelFail, text: "profile has 1 problem"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel() // each case has its own home, environment and Deps
			f := newFixture(t)
			if tc.setup != nil {
				tc.setup(t, f)
			}
			checks := f.run(t, tc.knobs...)
			// The check with the code and the text: on a slow machine more than one command can
			// time out, and the first agent.timeout is then claude --version.
			i := slices.IndexFunc(checks, func(c Check) bool { return c.Code == tc.code && strings.Contains(c.Message, tc.text) })
			if i < 0 || checks[i].Level != tc.level || checks[i].Problem == nil {
				t.Errorf("want %s %s %q in\n%s", tc.level, tc.code, tc.text, dump(checks))
			}
			if n := strings.Count(dump(checks), "| workspace.not_synced"); n > 1 {
				t.Errorf("workspace.not_synced %d times for one workspace in\n%s", n, dump(checks))
			}
			if strings.Contains(dump(checks), "sk-") {
				t.Errorf("a secret value reached the output:\n%s", dump(checks))
			}
		})
	}
}

// A workspace below full is an info line, and the sandbox's programs are asked for only while some
// workspace has the sandbox (ADR 0080).
func TestRun_SafetyLevels(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.d.GOOS = "linux"
	lower := func(name string, level profile.Safety) {
		ws := f.d.Machine.Profile.Workspaces[name]
		ws.Agent.Safety = level
		f.d.Machine.Profile.Workspaces[name] = ws
	}
	lower("acme", profile.SafetyBasic)
	if out := dump(f.run(t)); !strings.Contains(out, "dependency.sandbox_missing") {
		t.Errorf("ci has the sandbox and doctor does not ask for it:\n%s", out)
	}
	lower("ci", profile.SafetyOff)
	checks := f.run(t)
	if out := dump(checks); strings.Contains(out, "sandbox_") || strings.Contains(out, "sandbox Read rules") {
		t.Errorf("no workspace has the sandbox and doctor speaks of it:\n%s", out)
	}
	for text, workspace := range map[string]string{"safety is basic: ": "acme", "safety is off: ": "ci"} {
		i := slices.IndexFunc(checks, func(c Check) bool { return strings.Contains(c.Message, text) })
		if i < 0 || checks[i].Level != LevelInfo || checks[i].Problem != nil || !strings.Contains(checks[i].Scope, workspace) {
			t.Errorf("want an info line %q of %s in\n%s", text, workspace, dump(checks))
		}
	}
}

// Inside a session the shim started, the shim has taken its folder off PATH, so claude found
// elsewhere is not a failure: one info line says to check from a new shell (ADR 0055). A
// shell inside the session that puts the folder back is checked as usual.
func TestRun_ShimInsideSession(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.env["SQUADRN_SHIM_DEPTH"] = "1"
	f.env["PATH"] = f.bin + ":" + f.env["PATH"]
	mustWrite(t, filepath.Join(f.bin, "claude"), "#!/bin/sh\n")
	checks := f.run(t)
	out := dump(checks)
	if strings.Contains(out, "shim.not_first") || strings.Contains(out, "shim.missing") {
		t.Errorf("a shim failure inside a session:\n%s", out)
	}
	i := slices.IndexFunc(checks, func(c Check) bool { return c.Area == "shim" && c.Level == LevelInfo })
	if i < 0 || !strings.Contains(checks[i].Message, "claude not checked: this session's PATH leaves out") ||
		!strings.Contains(checks[i].Message, "run sqd doctor in a new shell") || checks[i].Problem != nil {
		t.Errorf("want the info line in\n%s", out)
	}
	if slices.ContainsFunc(checks, func(c Check) bool {
		return c.Area == "shim" && c.Level == LevelOK && strings.Contains(c.Message, "claude")
	}) {
		t.Errorf("claude counted as resolving to the shim:\n%s", out)
	}

	g := newFixture(t)
	g.env["SQUADRN_SHIM_DEPTH"] = "1"
	out = dump(g.run(t))
	if !strings.Contains(out, "resolve to") || strings.Contains(out, "not checked") {
		t.Errorf("want the ok line when the shims are on PATH:\n%s", out)
	}
}

// In a pool, the account in use fails as before; another account of the pool that is
// signed out only warns, as sqd use would switch to it; a pick no longer in the pool warns
// (ADR 0039).
func TestRun_PoolAccounts(t *testing.T) {
	at := func(checks []Check, scope, code string) (Check, bool) {
		for _, c := range checks {
			if c.Scope == scope && c.Code == code {
				return c, true
			}
		}
		return Check{}, false
	}
	scope := msg.Text("doctor.scope.workspace", map[string]string{"name": "acme"})
	f := newFixture(t)
	m := f.d.Machine
	acme := m.Profile.Workspaces["acme"]
	acme.Pools = map[profile.Agent][]string{profile.AgentClaude: {"acme-claude", "ci-claude"}}
	m.Profile.Workspaces["acme"] = acme

	checks := f.run(t, "CLAUDE_SIGNED_OUT=ci-claude")
	if c, ok := at(checks, scope, "auth.signed_out"); !ok || c.Level != LevelWarn || !strings.Contains(c.Message, "ci-claude") {
		t.Errorf("spare account signed out: %+v\n%s", c, dump(checks))
	}

	m.Selection = state.Selection{"acme": {"claude": "ci-claude"}}
	checks = f.run(t, "CLAUDE_SIGNED_OUT=ci-claude")
	if c, ok := at(checks, scope, "auth.signed_out"); !ok || c.Level != LevelFail {
		t.Errorf("account in use signed out: %+v\n%s", c, dump(checks))
	}

	m.Selection = state.Selection{"acme": {"claude": "gone-claude"}}
	checks = f.run(t)
	c, ok := at(checks, scope, "workspace.selection_stale")
	if !ok || c.Level != LevelWarn || c.Problem.Args["default"] != "acme-claude" {
		t.Errorf("stale pick: %+v\n%s", c, dump(checks))
	}
}

func TestRun_InfoLines(t *testing.T) {
	f := newFixture(t)
	ws := f.d.Machine.Profile.Workspaces["acme"]
	ws.Client = "Globex"
	f.d.Machine.Profile.Workspaces["acme"] = ws
	f.d.GOOS = "linux"
	mustWrite(t, filepath.Join(f.bin, "bwrap"), "#!/bin/sh\n")
	mustWrite(t, filepath.Join(f.bin, "socat"), "#!/bin/sh\n")
	checks := f.run(t, "CLAUDE_PLUGINS=not json")
	got := dump(checks)
	for _, w := range []string{
		"workspace acme | info | claude | workspace acme runs on an account of Acme Inc.",
		"machine | info | sandbox | sandbox Read rules do not cover shell commands on Linux",
		"workspace acme | info | plugin | the output of claude plugin list could not be read",
	} {
		if !strings.Contains(got, w) {
			t.Errorf("missing %q in\n%s", w, got)
		}
	}
	if Failed(checks) {
		t.Errorf("info lines are not problems:\n%s", got)
	}
}

func TestRunsStatusline_KnowsSquadrnsOwnForms(t *testing.T) {
	self := filepath.Join(t.TempDir(), "squadrn")
	mustWrite(t, self, "#!/bin/sh\n")
	for command, want := range map[string]bool{
		self + " statusline":        true,
		"sqd statusline":            true,
		"squadrn statusline":        true,
		"/opt/other/sqd statusline": false,
		"~/bin/status.sh":           false,
		"sqd statusline | tee x":    false,
		"echo sqd statusline":       false,
		"":                          false,
	} {
		if got := runsStatusline(command, self); got != want {
			t.Errorf("runsStatusline(%q) = %v, want %v", command, got, want)
		}
	}
}

// An account whose statusLine is the user's own gets an info line: sqd usage has no
// readings for it. sync's own statusLine says nothing.
func TestRun_NotesAStatusLineOfTheUsersOwn(t *testing.T) {
	f := newFixture(t)
	if got := dump(f.run(t)); strings.Contains(got, "statusLine") {
		t.Fatalf("sync's statusLine is reported:\n%s", got)
	}
	settings := filepath.Join(agent.Homes{Dirs: f.d.Dirs}.Dir(f.d.Machine.Profile.Accounts["ci-claude"]), "settings.json")
	b, err := os.ReadFile(settings)
	must(t, err)
	mustWrite(t, settings, strings.Replace(string(b), " statusline\"", " status.sh\"", 1))
	checks := f.run(t)
	want := "machine | info | usage | account ci-claude runs its own statusLine, so sqd usage has no readings for it"
	if got := dump(checks); !strings.Contains(got, want) || strings.Contains(got, "account acme-claude runs") {
		t.Errorf("want only %q in\n%s", want, got)
	}
	if Failed(checks) {
		t.Errorf("the info line is a problem:\n%s", dump(checks))
	}
}

func TestRun_OnlyOneWorkspace(t *testing.T) {
	f := newFixture(t)
	f.d.Only = "ci"
	for _, c := range f.run(t) {
		if c.Scope == "workspace acme" {
			t.Fatalf("checked acme with --workspace ci: %+v", c)
		}
	}
}

// The spec's budget: under 3 s even when an agent hangs, since each probe has a deadline
// and runs in parallel with the others.
func TestRun_HungAgentsStayWithinBudget(t *testing.T) {
	f := newFixture(t)
	f.d.Timeout = DefaultTimeout
	start := time.Now()
	checks := f.run(t, "CLAUDE_SLEEP=30")
	// budget cuts the run at 2.7 s; the rest is slack for a loaded test machine.
	if took := time.Since(start); took > 3500*time.Millisecond {
		t.Errorf("doctor took %v with hung agents", took)
	}
	n := 0
	for _, c := range checks {
		if c.Code == "agent.timeout" && strings.HasPrefix(c.Message, "claude auth status ") {
			n++
		}
	}
	if n != 2 { // acme-claude and ci-claude
		t.Errorf("%d timeouts of claude auth status in\n%s", n, dump(checks))
	}
}

// A probe still waiting for a slot when the run ends must record a timeout, not leave the
// zero value, which reads as "signed out" or "not found".
func TestSpawn_LateProbeSeesTheEndedRun(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	r := &runner{d: Deps{Timeout: time.Second}, ctx: ctx, sem: make(chan struct{}, 1)}
	r.sem <- struct{}{} // every slot taken
	cancel()
	var got error
	r.spawn(func(ctx context.Context) { got = ctx.Err() })
	r.wg.Wait()
	if !timedOut(got) {
		t.Fatalf("late probe ran with ctx.Err() = %v, want a timeout", got)
	}
}

func TestCommandBinary_ReadsTheQuotedPath(t *testing.T) {
	for cmd, want := range map[string]string{
		`[ -x '/a b/squadrn' ] || { echo x >&2; exit 2; }; exec '/a b/squadrn' internal hook guard-bash`:                        "/a b/squadrn",
		`[ -x '/it'\''s/squadrn' ] || exit 2; exec '/it'\''s/squadrn' internal hook gate-typecheck`:                             "/it's/squadrn",
		`exec /usr/bin/squadrn internal hook x`:                                                                                 "/usr/bin/squadrn",
		`[ -x '/Users/me/exec tools/squadrn' ] || { echo x >&2; exit 2; }; exec '/Users/me/exec tools/squadrn' internal hook x`: "/Users/me/exec tools/squadrn",
		`[ -x '/unclosed ] || exit 2`: "",
		`echo nothing`:                "",
	} {
		if got := commandBinary(cmd); got != want {
			t.Errorf("commandBinary(%q) = %q, want %q", cmd, got, want)
		}
	}
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	must(t, os.MkdirAll(filepath.Dir(path), 0o700))
	must(t, os.WriteFile(path, []byte(content), 0o700)) //nolint:gosec // test programs and files
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// Tab completion missing from the shell's startup file is an info line, never a problem; a
// shell squadrn does not edit, or one that loads it, gives no line (ADR 0041).
func TestRun_CompletionOffIsInfo(t *testing.T) {
	f := newFixture(t)
	f.d.Completion = func() (string, bool) { return filepath.Join(f.d.Home, ".zshrc"), false }
	checks := f.run(t)
	if Failed(checks) {
		t.Fatalf("missing completion is a problem:\n%s", dump(checks))
	}
	want := "machine | info | completion | tab completion is off; sqd init adds it to ~/.zshrc"
	if got := dump(checks); !strings.Contains(got, want) {
		t.Errorf("missing %q in\n%s", want, got)
	}
	for _, c := range []func() (string, bool){
		func() (string, bool) { return filepath.Join(f.d.Home, ".zshrc"), true },
		func() (string, bool) { return "", false },
	} {
		f.d.Completion = c
		if got := dump(f.run(t)); strings.Contains(got, "completion") {
			t.Errorf("unexpected completion line in\n%s", got)
		}
	}
}

// The plan of the sign-in shows on the account's line (ADR 0045).
func TestRun_ShowsThePlanOfTheSignIn(t *testing.T) {
	f := newFixture(t)
	checks := f.run(t)
	if !slices.ContainsFunc(checks, func(c Check) bool {
		return strings.HasSuffix(c.Message, "signed in with a claude.ai subscription, team plan")
	}) {
		t.Errorf("no plan on the account line:\n%s", dump(checks))
	}
}

// A folder of an account the profile no longer has is named, with the command that deletes
// it; an info line, not a problem.
func TestRun_NamesUnusedAccountFolders(t *testing.T) {
	f := newFixture(t)
	old := agent.Homes{Dirs: f.d.Dirs}.Dir(profile.Account{Name: "old-claude", Agent: profile.AgentClaude})
	if err := os.MkdirAll(old, 0o700); err != nil {
		t.Fatal(err)
	}
	checks := f.run(t)
	i := slices.IndexFunc(checks, func(c Check) bool { return c.Area == "account" })
	if i < 0 || checks[i].Level != LevelInfo || !strings.Contains(checks[i].Message, "old-claude; sqd account purge <name>") {
		t.Errorf("want an info line naming old-claude:\n%s", dump(checks))
	}
	for _, c := range checks {
		if c.Area == "account" && strings.Contains(c.Message, "acme-claude") {
			t.Errorf("named an account the profile has: %s", c.Message)
		}
	}
}
