package workspace

import (
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/profile"
)

func TestAdvisorProblem(t *testing.T) {
	set := profile.Workspace{Name: "acme", Pools: map[profile.Agent][]string{profile.AgentClaude: {"a"}}, Agent: profile.AgentConfig{Advisor: "opus"}}
	unset := set
	unset.Agent.Advisor = ""
	codex := profile.Workspace{Name: "acme", Pools: map[profile.Agent][]string{profile.AgentCodex: {"c"}}, Agent: profile.AgentConfig{Advisor: "opus"}}
	for _, tt := range []struct {
		name, keep string
		ws         profile.Workspace
		want       bool
	}{
		{"set", "", set, true},
		{"no advisor", "", unset, false},
		{"no Claude account", "", codex, false},
		{"kept on purpose", "1", set, false},
		{"the variable says no", "0", set, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e := AdvisorProblem(tt.ws, func(name string) string {
				if name == "CLAUDE_CODE_ENABLE_DEPRECATED_ADVISOR" {
					return tt.keep
				}
				return ""
			})
			if (e != nil) != tt.want || e != nil && (e.Code != "workspace.advisor_deprecated" || e.Args["workspace"] != "acme") {
				t.Errorf("AdvisorProblem = %+v, want a problem: %v", e, tt.want)
			}
		})
	}
}
