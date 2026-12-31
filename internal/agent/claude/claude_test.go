package claude

import (
	"slices"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

var dirs = xdg.Dirs{Config: "/c", Data: "/d", State: "/s"}

func values(vars []agent.EnvVar) (set map[string]string, unset []string) {
	set = map[string]string{}
	for _, v := range vars {
		if v.Value == nil {
			unset = append(unset, v.Name)
		} else {
			set[v.Name] = *v.Value
		}
	}
	return set, unset
}

func TestEnv_PointsAtTheAccount(t *testing.T) {
	set, _ := values(New(agent.Homes{Dirs: dirs}, "1.2.3", agent.Host{}).Env(profile.Account{Name: "acme-claude", Agent: profile.AgentClaude}, profile.Workspace{}))

	want := map[string]string{
		"CLAUDE_CONFIG_DIR":       "/d/accounts/claude/acme-claude",
		"ANTHROPIC_CONFIG_DIR":    "/d/accounts/claude/acme-claude/anthropic",
		"CLAUDE_CODE_PLUGIN_DIRS": "/d/core/1.2.3/plugins",
	}
	for k, v := range want {
		if set[k] != v {
			t.Errorf("%s = %q, want %q", k, set[k], v)
		}
	}
}

func TestEnv_UnsetsCredentialVarsByAuth(t *testing.T) {
	wif := []string{"ANTHROPIC_FEDERATION_RULE_ID", "ANTHROPIC_ORGANIZATION_ID", "ANTHROPIC_SERVICE_ACCOUNT_ID", "ANTHROPIC_WORKSPACE_ID", "ANTHROPIC_IDENTITY_TOKEN_FILE"}
	for _, auth := range []profile.Auth{profile.AuthSubscription, profile.AuthAPIKey, profile.AuthWIF} {
		_, unset := values(New(agent.Homes{Dirs: dirs}, "1", agent.Host{}).Env(profile.Account{Name: "a", Agent: profile.AgentClaude, Auth: auth}, profile.Workspace{}))
		for _, name := range credentialVars {
			kept := auth == profile.AuthWIF && slices.Contains(wif, name)
			if slices.Contains(unset, name) == kept {
				t.Errorf("auth %s: %s unset = %v, want %v", auth, name, !kept, !kept)
			}
		}
	}
}

func TestEnv_PluginDirIsAList(t *testing.T) {
	for _, v := range New(agent.Homes{Dirs: dirs}, "1", agent.Host{}).Env(profile.Account{Name: "a"}, profile.Workspace{}) {
		if v.List != (v.Name == "CLAUDE_CODE_PLUGIN_DIRS") {
			t.Errorf("%s: List = %v", v.Name, v.List)
		}
	}
}

func TestLaunchArgs_LoadsTheWorkspaceSettings(t *testing.T) {
	got := New(agent.Homes{Dirs: dirs}, "1", agent.Host{}).LaunchArgs(profile.Account{}, profile.Workspace{Name: "acme"})
	if !slices.Equal(got, []string{"--settings", "/d/workspaces/acme/settings.json"}) {
		t.Fatalf("LaunchArgs() = %q", got)
	}
	if New(agent.Homes{Dirs: dirs}, "1", agent.Host{}).Name() != "claude" {
		t.Fatal("Name() is not claude")
	}
}
