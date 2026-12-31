package profile

import "testing"

func TestAccountSafety_LowestOfItsWorkspaces(t *testing.T) {
	ws := func(level Safety, accounts ...string) Workspace {
		return Workspace{Pools: map[Agent][]string{AgentClaude: accounts}, Agent: AgentConfig{Safety: level}}
	}
	p := &Profile{Workspaces: map[string]Workspace{
		"unset": ws("", "alone", "pair", "three"),
		"basic": ws(SafetyBasic, "other", "pair", "three"), // pair as a spare of the pool
		"off":   ws(SafetyOff, "three"),
		"codex": {Pools: map[Agent][]string{AgentCodex: {"alone"}}, Agent: AgentConfig{Safety: SafetyOff}},
	}}
	for name, want := range map[string]Safety{
		"alone": SafetyFull, "pair": SafetyBasic, "other": SafetyBasic, "three": SafetyOff, "unused": SafetyFull,
	} {
		if got := p.AccountSafety(name); got != want {
			t.Errorf("AccountSafety(%s) = %s, want %s", name, got, want)
		}
	}
}

func TestUsesSandbox(t *testing.T) {
	claude := func(level Safety) Workspace {
		return Workspace{Pools: map[Agent][]string{AgentClaude: {"dev"}}, Agent: AgentConfig{Safety: level}}
	}
	codex := Workspace{Pools: map[Agent][]string{AgentCodex: {"ci"}}}
	tests := []struct {
		name string
		ws   map[string]Workspace
		want bool
	}{
		{"no workspace yet", nil, true},
		{"one full", map[string]Workspace{"a": claude(""), "b": claude(SafetyOff)}, true},
		{"none full", map[string]Workspace{"a": claude(SafetyBasic), "b": claude(SafetyOff)}, false},
		{"full for codex only", map[string]Workspace{"a": claude(SafetyBasic), "b": codex}, false},
	}
	for _, tt := range tests {
		if got := (&Profile{Workspaces: tt.ws}).UsesSandbox(); got != tt.want {
			t.Errorf("%s: UsesSandbox = %v, want %v", tt.name, got, tt.want)
		}
	}
}
