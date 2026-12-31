package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/compat"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/workspace"
)

// Each state, with the first one that applies when several do.
func TestAgentStates(t *testing.T) {
	c, _ := compat.For("claude")
	uses := &profile.Profile{Accounts: map[string]profile.Account{"b": {Name: "b", Agent: profile.AgentClaude}, "a": {Name: "a", Agent: profile.AgentClaude}}}
	tests := []struct {
		name, version string
		prof          *profile.Profile
		want          string
	}{
		{"ready", c.MinVersion, uses, agentReady},
		{"no account", c.MinVersion, &profile.Profile{}, agentNoAccount},
		{"too old", "0.0.1", &profile.Profile{}, agentTooOld},
		{"at the ceiling", c.Ceiling, uses, agentTooNew},
		{"no version", "", uses, agentUnknownVersion},
		{"not a release", "1.2.3nightly", uses, agentUnknownVersion},
		{"not installed", "none", uses, agentNotInstalled},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bin := filepath.Join(t.TempDir(), "claude")
			writeProgram(t, bin, "#!/bin/sh\necho '"+tt.version+" (Claude Code)'\n")
			m := workspace.Machine{Profile: tt.prof, Host: agent.Host{Find: func(name string) (string, error) {
				if name != "claude" || tt.version == "none" {
					return "", agent.ErrNotInstalled
				}
				return bin, nil
			}}}
			states := agentStates(context.Background(), m)
			if len(states) != len(profile.Agents()) || states[0].name != "claude" || states[0].state != tt.want {
				t.Fatalf("states = %+v, want claude %s", states, tt.want)
			}
			if s := states[0]; s.needed() != (tt.prof == uses) || s.installed() != (tt.want != agentNotInstalled) || s.label() == "" {
				t.Errorf("state = %+v, needed %v, installed %v, label %q", s, s.needed(), s.installed(), s.label())
			}
			if tt.prof == uses && strings.Join(states[0].accounts, " ") != "a b" {
				t.Errorf("accounts = %q", states[0].accounts)
			}
		})
	}
}

// With only Codex on the machine the guide is about Codex, up to the first session (ADR 0081).
func TestInitGuide_OnlyCodex(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "app")
	env := withoutAgent(t, dir, "claude")
	writeProgram(t, filepath.Join(mkdirAll(t, env["HOME"], ".claude", "skills", "x"), "SKILL.md"), "x") // of a Claude Code that is gone
	out, errOut := onTerminal(t, env, []string{
		"y", "y", // the PATH and completion lines
		"", "", // a Codex account named personal
		"", "", // this folder as workspace app
		"y", "n", // apply the plan, sign in later
	}, "init", "--template")
	if !strings.Contains(errOut, "Add a Codex account now?") || strings.Contains(strings.ReplaceAll(out+errOut, dir, ""), "laude") {
		t.Errorf("stdout:\n%s\nstderr:\n%s", out, errOut)
	}
	prof := readAt(t, env["HOME"], ".config/squadrn/profile/squadrn.toml")
	if !strings.Contains(prof, "codex = \"personal\"") && !strings.Contains(prof, "codex  = \"personal\"") {
		t.Errorf("squadrn.toml:\n%s", prof)
	}
}

// The question of workspace add is about the agent it is for.
func TestWorkspaceAdd_AsksForACodexAccount(t *testing.T) {
	env := withoutAgent(t, filepath.Join(t.TempDir(), "app"), "claude")
	onTerminal(t, env, nil, "init", "--template", "--yes")
	for _, name := range []string{"alpha", "beta"} {
		onTerminal(t, env, nil, "account", "add", "codex", name, "--yes")
	}
	out, errOut := onTerminal(t, env, []string{"gamma", "beta", "y"}, "workspace", "add", "app")
	if !strings.Contains(errOut, "Codex account for the workspace (alpha, beta):") ||
		!strings.Contains(errOut, "gamma is not a Codex account of the profile.") || !strings.Contains(out, `codex = "beta"`) {
		t.Errorf("stdout:\n%s\nstderr:\n%s", out, errOut)
	}
}

// With no agent there is nothing to ask but the shell lines.
func TestInitGuide_NoAgent(t *testing.T) {
	env := withoutAgent(t, filepath.Join(t.TempDir(), "app"), "claude", "codex")
	out, errOut := onTerminal(t, env, []string{"y", "y"}, "init", "--template")
	if strings.Contains(errOut, "account") || strings.Contains(errOut, "warning") || strings.Contains(out, "Next") {
		t.Errorf("stdout:\n%s\nstderr:\n%s", out, errOut)
	}
	if !strings.Contains(out, "Open a new shell to start using the shims.\nNo coding agent is installed yet.") {
		t.Errorf("stdout:\n%s", out)
	}
}

func TestFirstSession(t *testing.T) {
	prof := &profile.Profile{Workspaces: map[string]profile.Workspace{
		"b": {Name: "b", Dir: "/b"}, "a": withAccounts(profile.Workspace{Name: "a", Dir: "/a"}, profile.AgentCodex),
	}}
	t.Chdir(t.TempDir())
	a := &app{getenv: func(string) string { return "" }}
	for _, tt := range []struct {
		installed []profile.Agent
		want      string
	}{
		{[]profile.Agent{profile.AgentClaude, profile.AgentCodex}, "cd /a && codex"},
		{[]profile.Agent{profile.AgentClaude}, installStep("codex")},
		{nil, installStep("codex")},
	} {
		if got := a.firstSession(prof, tt.installed); got != tt.want {
			t.Errorf("firstSession(%v) = %q, want %q", tt.installed, got, tt.want)
		}
	}
	if !strings.Contains(installStep("codex"), "open https://") {
		t.Errorf("installStep = %q", installStep("codex"))
	}
}

// A workspace for the account of the first installed agent, and on a machine without agents, as
// after cloning a profile, for that of any.
func TestGuideWorkspace(t *testing.T) {
	account := func(name string, ag profile.Agent) profile.Account { return profile.Account{Name: name, Agent: ag} }
	both := map[string]profile.Account{"c": account("c", profile.AgentClaude), "x": account("x", profile.AgentCodex)}
	t.Chdir(t.TempDir())
	a := &app{getenv: func(string) string { return "" }}
	for _, tt := range []struct {
		name      string
		accounts  map[string]profile.Account
		installed []profile.Agent
		want      string
	}{
		{"both", both, profile.Agents(), "c"},
		{"only Codex", both, []profile.Agent{profile.AgentCodex}, "x"},
		{"none", both, nil, "c"},
		{"the account is of the second", map[string]profile.Account{"x": both["x"]}, profile.Agents(), "x"},
		{"no account for what is here", map[string]profile.Account{"c": both["c"]}, []profile.Agent{profile.AgentCodex}, "c"},
		{"no account", nil, profile.Agents(), ""},
		{"a choice", map[string]profile.Account{"c": both["c"], "d": account("d", profile.AgentClaude), "x": both["x"]}, profile.Agents(), ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, _, acct, ok := a.guideWorkspace(&profile.Profile{Accounts: tt.accounts}, tt.installed)
			if acct.Name != tt.want || ok != (tt.want != "") {
				t.Errorf("account %q, %v; want %q", acct.Name, ok, tt.want)
			}
		})
	}
}

func mkdirAll(t *testing.T, elem ...string) string {
	t.Helper()
	dir := filepath.Join(elem...)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}

func withAccounts(ws profile.Workspace, ag profile.Agent) profile.Workspace {
	ws.SetAccount(ag, "x")
	return ws
}
