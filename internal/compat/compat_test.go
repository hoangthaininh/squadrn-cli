package compat

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestAgents_Parse(t *testing.T) {
	for _, name := range []string{"claude", "codex"} {
		a, ok := For(name)
		if !ok || !strings.HasPrefix(a.InstallURL, "https://") || len(a.NonSession) == 0 {
			t.Errorf("For(%q) = %+v, %v", name, a, ok)
		}
	}
	if _, ok := For("gemini"); ok {
		t.Error("For(gemini) found an agent squadrn does not support")
	}
}

// The background-session commands must be in the list, or a flag inserted before them
// turns them into a prompt that opens a paid session.
func TestAgents_ClaudeKeepsBackgroundCommandsBare(t *testing.T) {
	a, _ := For("claude")
	for _, c := range []string{"daemon", "attach", "logs", "stop", "kill", "rm", "respawn", "auth", "--version"} {
		if !a.IsNonSession(c) {
			t.Errorf("%q opens no session but is not listed", c)
		}
	}
	if a.IsNonSession("-p") || a.IsNonSession("fix the tests") {
		t.Error("a prompt or -p was treated as a command without a session")
	}
}

// Codex lists session commands in the Commands section of its help next to commands that
// open none, so they are listed apart and outrank the help cache (ADR 0016).
func TestAgents_CodexSessionCommands(t *testing.T) {
	a, _ := For("codex")
	for _, c := range []string{"exec", "review", "resume", "fork", "agents"} {
		if !a.IsSession(c) || a.IsNonSession(c) {
			t.Errorf("%q opens a session: IsSession = %v, IsNonSession = %v", c, a.IsSession(c), a.IsNonSession(c))
		}
	}
	for _, c := range []string{"app", "app-server", "remote-control", "sandbox", "debug", "apply", "queue",
		"archive", "unarchive", "delete", "migrate-rollouts", "migrate-nfs-db", "cloud", "exec-server", "help"} {
		if !a.IsNonSession(c) {
			t.Errorf("%q opens no session but is not listed", c)
		}
	}
}

func TestAgents_ClaudeLists(t *testing.T) {
	a, _ := For("claude")
	if !a.IsNonSession("accept-program") {
		t.Error("accept-program opens no session but is not listed")
	}
	// Documented in the CLI reference but left out of claude --help, so the help cache never has them.
	for _, c := range []string{"self-hosted-runner", "self-hosted-agent-proxy"} {
		if !a.IsNonSession(c) {
			t.Errorf("%q opens no session but is not listed", c)
		}
	}
	for _, c := range []string{"remote-control", "rc"} {
		if !a.IsServer(c) || a.IsNonSession(c) || a.IsSession(c) {
			t.Errorf("%q takes its settings after its name but is not listed for that", c)
		}
	}
	if len(a.Session) != 0 {
		t.Errorf("Claude opens sessions with flags and prompts, not subcommands: %q", a.Session)
	}
}

func TestAgents_ListsDoNotOverlap(t *testing.T) {
	for _, name := range []string{"claude", "codex"} {
		a, _ := For(name)
		for _, c := range a.Session {
			if a.IsNonSession(c) {
				t.Errorf("%s: %q is in both lists", name, c)
			}
		}
		for _, c := range a.Server {
			if a.IsNonSession(c) || a.IsSession(c) {
				t.Errorf("%s: %q is in two lists", name, c)
			}
		}
	}
}

func TestAgents_TestedRange(t *testing.T) {
	for _, name := range []string{"claude", "codex"} {
		a, _ := For(name)
		lo, okLo := ParseVersion(a.MinVersion)
		hi, okHi := ParseVersion(a.MaxVersion)
		if !okLo || !okHi || lo.Compare(hi) > 0 {
			t.Errorf("%s: tested range %q to %q is not a range", name, a.MinVersion, a.MaxVersion)
		}
	}
	claude, _ := For("claude")
	if claude.MinVersion != "2.1.293" {
		t.Errorf("Claude Code minimum = %s, the spec says 2.1.293", claude.MinVersion)
	}
}

// The ceiling lies past max_version, on a minor boundary, and no further than the rule of
// ADR 0032: the next minor from 1.0 on, five minors ahead for 0.x.
func TestAgents_CeilingFollowsRule(t *testing.T) {
	for _, name := range []string{"claude", "codex"} {
		a, _ := For(name)
		hi, _ := ParseVersion(a.MaxVersion)
		top, ok := ParseVersion(a.Ceiling)
		bound := hi.HighestCeiling()
		if !ok || top.Compare(hi) <= 0 || top.Patch != 0 || top.Compare(bound) > 0 {
			t.Errorf("%s: ceiling %q, want above %s and at most %s", name, a.Ceiling, a.MaxVersion, bound)
		}
	}
}

func TestVersion_HighestCeiling(t *testing.T) {
	for v, want := range map[Version]string{{0, 180, 3}: "0.185.0", {2, 1, 358}: "2.2.0", {1, 0, 0}: "1.1.0"} {
		if got := v.HighestCeiling().String(); got != want {
			t.Errorf("%s: ceiling %s, want %s", v, got, want)
		}
	}
}

func TestAgent_Fit(t *testing.T) {
	a := Agent{MinVersion: "2.1.293", MaxVersion: "2.1.337", Ceiling: "2.2.0"}
	cases := []struct {
		v    string
		want Fit
	}{
		{"2.1.293", FitTested},
		{"2.1.300", FitTested},
		{"2.1.337", FitTested},
		{"2.1.338", FitAccepted},
		{"2.1.340", FitAccepted},
		{"2.1.999", FitAccepted},
		{"2.1.300-beta.1", FitAccepted},
		{"2.1.340-beta.1", FitAccepted},
		{"2.1.340+build.5", FitAccepted},
		{"2.2.0", FitNewer},
		{"2.2.0-beta.1", FitNewer},
		{"2.3.1", FitNewer},
		{"3.0.0", FitNewer},
		{"2.1.292", FitOlder},
		{"2.1.293-rc.1", FitOlder},
		{"1.9.999", FitOlder},
		{"", FitUnreadable},
		{"unknown", FitUnreadable},
		{"2.1", FitUnreadable},
		{"v2.1.337", FitUnreadable},
		{"2.1.340-", FitUnreadable},
		{"2.1.x-beta", FitUnreadable},
	}
	for _, c := range cases {
		if got := a.Fit(c.v); got != c.want {
			t.Errorf("Fit(%q) = %d, want %d", c.v, got, c.want)
		}
	}
	if got := (Agent{MinVersion: "2.1.293", MaxVersion: "2.1.337"}).Fit("2.1.300"); got != FitUnreadable {
		t.Errorf("Fit without a ceiling = %d, want FitUnreadable", got)
	}
	codex, _ := For("codex")
	hi, _ := ParseVersion(codex.MaxVersion)
	newer := fmt.Sprintf("%d.%d.%d", hi.Major, hi.Minor, hi.Patch+1)
	for v, want := range map[string]Fit{codex.MaxVersion: FitTested, newer: FitAccepted, codex.Ceiling: FitNewer, "0.170.9": FitOlder} {
		if got := codex.Fit(v); got != want {
			t.Errorf("codex Fit(%q) = %d, want %d", v, got, want)
		}
	}
}

func TestParseVersion(t *testing.T) {
	cases := []struct {
		in   string
		want Version
		ok   bool
	}{
		{"2.1.337", Version{2, 1, 337}, true},
		{"0.171.0", Version{0, 171, 0}, true},
		{"v2.1.337", Version{}, false},
		{"2.1", Version{}, false},
		{"2.1.x", Version{}, false},
		{"2.1.337-beta", Version{}, false},
		{"01.2.3", Version{}, false},
		{"99999999999999999999.0.0", Version{}, false},
	}
	for _, c := range cases {
		got, ok := ParseVersion(c.in)
		if got != c.want || ok != c.ok {
			t.Errorf("ParseVersion(%q) = %v, %v; want %v, %v", c.in, got, ok, c.want, c.ok)
		}
	}
	if (Version{2, 1, 9}).Compare(Version{2, 1, 10}) >= 0 || (Version{2, 2, 0}).Compare(Version{2, 1, 99}) <= 0 {
		t.Error("Compare does not order versions numerically")
	}
}

func TestAgents_ClaudeModels(t *testing.T) {
	a, _ := For("claude")
	m := a.Models
	if len(m.Tier) == 0 || len(m.Session) == 0 || len(m.LongContext) == 0 || len(m.Advisor) == 0 {
		t.Fatalf("models are missing: %+v", m)
	}
	for _, s := range m.Session {
		if slices.Contains(m.Tier, s) {
			t.Errorf("%q is listed as both a tier and a session-only model", s)
		}
	}
}

func TestToolchains_EveryPresetIsComplete(t *testing.T) {
	names := ToolchainNames()
	if !slices.Equal(names, []string{"pnpm", "npm", "yarn", "bun", "go", "uv"}) {
		t.Errorf("toolchains = %v, the spec lists pnpm, npm, yarn, bun, go, uv", names)
	}
	for _, name := range names {
		tc, ok := ToolchainNamed(name)
		if !ok || len(tc.Lockfiles) == 0 || len(tc.Allow) == 0 || tc.Gate == "" || len(tc.Domains) == 0 {
			t.Errorf("%s: incomplete preset %+v", name, tc)
		}
		for _, rule := range tc.Allow {
			if !strings.HasPrefix(rule, "Bash(") || !strings.HasSuffix(rule, " *)") {
				t.Errorf("%s: allow rule %q is not Bash(<command> *)", name, rule)
			}
		}
	}
	if _, ok := ToolchainNamed("maven"); ok {
		t.Error("found a toolchain the spec does not list")
	}
}

// One row of the spec's table, so a data edit that breaks a preset fails here.
func TestToolchains_PnpmMatchesTheSpec(t *testing.T) {
	tc, _ := ToolchainNamed("pnpm")
	want := Toolchain{
		Name:      "pnpm",
		Lockfiles: []string{"pnpm-lock.yaml"},
		Allow:     []string{"Bash(pnpm test *)", "Bash(pnpm lint *)", "Bash(pnpm typecheck *)"},
		Gate:      "pnpm typecheck",
		Domains:   []string{"registry.npmjs.org"},
	}
	if !reflect.DeepEqual(tc, want) {
		t.Errorf("pnpm = %+v, want %+v", tc, want)
	}
}

// A command that makes a new token, or stops what keeps the old one, must not need the token.
func TestWorksSignedOut(t *testing.T) {
	claude, _ := For("claude")
	for _, tt := range []struct {
		args string
		want bool
	}{
		{"", false},
		{"setup-token", true},
		{"--version", true},
		{"auth login", true},
		{"auth logout", true},
		{"auth status", false},
		{"auth", false},
		{"daemon stop --any", true},
		{"daemon start", false},
		{"-p setup-token", false},
		{"-p --version", false},
		{"--bg-spare", false},
	} {
		if got := claude.WorksSignedOut(strings.Fields(tt.args)); got != tt.want {
			t.Errorf("WorksSignedOut(%q) = %v", tt.args, got)
		}
	}
	codex, _ := For("codex")
	if codex.WorksSignedOut([]string{"login"}) {
		t.Error("codex takes no token, so nothing is exempt")
	}
}
