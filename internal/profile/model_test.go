package profile

import "testing"

func TestModel_PicksByAgentPlanAndTier(t *testing.T) {
	p := loadSample(t, t.TempDir())
	tests := []struct {
		account string
		tier    Tier
		want    string
		ok      bool
	}{
		{"acme-claude", TierDeep, "opus", true},
		{"acme-claude", TierFast, "haiku", true},
		{"personal-claude", TierDeep, "sonnet", true},
		{"acme-codex-ci", TierFast, "gpt-6-luna", true},
		{"acme-codex-ci", TierBalanced, "gpt-6.2-sol", true},
	}
	for _, tt := range tests {
		got, ok := p.Model(p.Accounts[tt.account], tt.tier)
		if got != tt.want || ok != tt.ok {
			t.Errorf("Model(%s, %s) = %q, %v; want %q, %v", tt.account, tt.tier, got, ok, tt.want, tt.ok)
		}
	}
}

func TestModel_MissingTableOrTier(t *testing.T) {
	p := loadSample(t, t.TempDir())
	for _, a := range []Account{
		{Agent: AgentClaude, Plan: "max"},
		{Agent: "gemini"},
	} {
		if got, ok := p.Model(a, TierDeep); ok || got != "" {
			t.Errorf("Model(%+v) = %q, %v; want none", a, got, ok)
		}
	}
	if got, ok := (&Profile{}).Model(Account{Agent: AgentCodex}, TierFast); ok || got != "" {
		t.Errorf("Model without [tier.codex] = %q, %v; want none", got, ok)
	}
	if _, ok := p.Model(p.Accounts["acme-claude"], "huge"); ok {
		t.Error("Model with an unknown tier found a model")
	}
}
