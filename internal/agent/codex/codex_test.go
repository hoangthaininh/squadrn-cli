package codex

import (
	"slices"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

var dirs = xdg.Dirs{Data: "/d"}

func TestEnv_SetsHomeAndUnsetsCredentials(t *testing.T) {
	for _, tt := range []struct {
		auth  profile.Auth
		unset []string
	}{
		{profile.AuthSubscription, []string{"CODEX_API_KEY", "CODEX_ACCESS_TOKEN", "OPENAI_FEDERATION_RULE_ID", "OPENAI_IDENTITY_TOKEN_FILE"}},
		{profile.AuthAPIKey, []string{"CODEX_API_KEY", "CODEX_ACCESS_TOKEN", "OPENAI_FEDERATION_RULE_ID", "OPENAI_IDENTITY_TOKEN_FILE"}},
		{profile.AuthWIF, []string{"CODEX_API_KEY", "CODEX_ACCESS_TOKEN"}},
	} {
		vars := New(agent.Homes{Dirs: dirs}, nil, agent.Host{}).Env(profile.Account{Name: "acme-codex", Agent: profile.AgentCodex, Auth: tt.auth}, profile.Workspace{})
		var unset []string
		for _, v := range vars[1:] {
			if v.Value != nil {
				t.Errorf("%s is set", v.Name)
			}
			unset = append(unset, v.Name)
		}
		if vars[0].Name != "CODEX_HOME" || *vars[0].Value != "/d/accounts/codex/acme-codex" || !slices.Equal(unset, tt.unset) {
			t.Errorf("auth %s: Env() = %v, unset %v", tt.auth, *vars[0].Value, unset)
		}
	}
}

func TestLaunchArgs_OverridesModelOnlyForATier(t *testing.T) {
	c := New(agent.Homes{Dirs: dirs}, map[profile.Tier]string{profile.TierFast: "gpt-6-luna"}, agent.Host{})
	tests := []struct {
		tier profile.Tier
		want []string
	}{
		{profile.TierFast, []string{"-c", `model="gpt-6-luna"`}},
		{"", nil},
		{profile.TierDeep, nil}, // no [tier.codex] entry: Codex keeps its own default
	}
	for _, tt := range tests {
		w := profile.Workspace{Agent: profile.AgentConfig{Tier: tt.tier}}
		if got := c.LaunchArgs(profile.Account{}, w); !slices.Equal(got, tt.want) {
			t.Errorf("tier %q: LaunchArgs() = %q, want %q", tt.tier, got, tt.want)
		}
	}
	if c.Name() != "codex" {
		t.Fatal("Name() is not codex")
	}
}
