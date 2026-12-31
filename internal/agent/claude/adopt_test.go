package claude

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/agent/agenttest"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
)

func adopter(host agent.Host) *Claude {
	host.Home, host.Binary = agenttest.Home, agenttest.Binary
	return New(agent.Homes{Dirs: planDirs, Home: agenttest.Home, Adopted: "acme-claude"}, "1.0.0", host)
}

// Nothing of the plan is in ~/.claude, whatever the profile says about the account (ADR 0079).
func TestPlan_AdoptedWritesNothingInClaudeDir(t *testing.T) {
	p := agenttest.Profile(t)
	acct := p.Accounts["acme-claude"]
	acct.OwnSetup, acct.OwnMcp = true, true
	p.Accounts["acme-claude"] = acct
	c := adopter(agent.Host{})
	changes := c.Plan(acct, *p)
	if len(changes) == 0 {
		t.Fatal("an empty plan")
	}
	for _, ch := range changes {
		if !strings.HasPrefix(ch.Path, planDirs.Data+"/") || ch.Symlink != "" || ch.JSONKey != "" {
			t.Errorf("change outside squadrn's own files: %+v", ch)
		}
	}
	if args := c.LaunchArgs(acct, p.Workspaces["acme"]); !slices.Equal(args, []string{"--settings", planDirs.Data + "/workspaces/acme/settings.adopted.json"}) {
		t.Errorf("LaunchArgs = %q", args)
	}
}

// The layer has what the account's settings.json would, and the workspace's settings for the
// accounts next to it in the pool stay as they are without adoption.
func TestPlan_AdoptedLayer(t *testing.T) {
	p := agenttest.Profile(t)
	acct := p.Accounts["acme-claude"]
	regular := plan(t, "acme-claude")
	for _, own := range []bool{false, true} {
		changes := adopter(agent.Host{OwnStatusLine: own}).Plan(acct, *p)
		shared := agent.SettingsFile(planDirs, "acme")
		if got, want := string(change(t, changes, shared).Content), string(change(t, regular, shared).Content); got != want {
			t.Errorf("settings.json changed:\n%s\nwant\n%s", got, want)
		}
		account := merge(t, regular, filepath.Join(planDirs.Data, "accounts", "claude", "acme-claude", "settings.json"))
		for _, path := range []string{planDirs.Data + "/workspaces/acme/settings.adopted.json", planDirs.Data + "/accounts/claude/acme-claude/outside.json"} {
			var got map[string]any
			if err := json.Unmarshal(change(t, changes, path).Content, &got); err != nil {
				t.Fatal(err)
			}
			for key := range account {
				_, has := got[key]
				want := key != "processWrapper" && key != "claudeMdExcludes" && (key != "statusLine" || !own)
				if has != want {
					t.Errorf("own statusLine %v: %s in %s = %v, want %v", own, key, path, has, want)
				}
			}
		}
	}
}

func TestEnv_Adopted(t *testing.T) {
	c := adopter(agent.Host{})
	set, unset := values(c.Env(profile.Account{Name: "acme-claude", Agent: profile.AgentClaude, Auth: profile.AuthSubscription}, profile.Workspace{}))
	for _, name := range append([]string{"CLAUDE_CONFIG_DIR", "ANTHROPIC_CONFIG_DIR"}, credentialVars...) {
		if _, isSet := set[name]; isSet || !slices.Contains(unset, name) {
			t.Errorf("%s is not unset", name)
		}
	}
	if got, want := set[wrapperVar], agenttest.Binary+" internal launch"; got != want {
		t.Errorf("%s = %q, want %q", wrapperVar, got, want)
	}
	set, _ = values(c.Env(profile.Account{Name: "home-claude", Agent: profile.AgentClaude}, profile.Workspace{}))
	if set["CLAUDE_CONFIG_DIR"] == "" || set[wrapperVar] != "" {
		t.Errorf("another account = %v", set)
	}
}

// Outside every workspace only the agent view gets anything, and only when it runs on ~/.claude.
func TestOutsideEnv(t *testing.T) {
	none := func(string) string { return "" }
	c := adopter(agent.Host{})
	if vars := c.OutsideEnv([]string{"agents"}, none); len(vars) != 1 || vars[0].Name != "CLAUDE_CODE_PLUGIN_DIRS" {
		t.Errorf("agents = %v", vars)
	}
	other := New(agent.Homes{Dirs: planDirs}, "1.0.0", agent.Host{})
	for name, vars := range map[string][]agent.EnvVar{
		"no arguments":       c.OutsideEnv(nil, none),
		"a session":          c.OutsideEnv([]string{"--bg", "agents"}, none),
		"another folder":     c.OutsideEnv([]string{"agents"}, func(string) string { return "/x" }),
		"no adopted account": other.OutsideEnv([]string{"agents"}, none),
	} {
		if len(vars) != 0 {
			t.Errorf("%s = %v", name, vars)
		}
	}
}

func TestHasStatusLine(t *testing.T) {
	for content, want := range map[string]bool{
		`{"statusLine": {"type": "command", "command": "x"}}`: true,
		`{"statusLine": null}`:                                false, `{"model": "opus"}`: false, `not json`: false, "": false,
	} {
		home := t.TempDir()
		if err := os.MkdirAll(filepath.Join(home, ".claude"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, ".claude", "settings.json"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := HasStatusLine(home); got != want {
			t.Errorf("HasStatusLine(%q) = %v", content, got)
		}
	}
	if HasStatusLine(t.TempDir()) {
		t.Error("no file has a statusLine")
	}
}
