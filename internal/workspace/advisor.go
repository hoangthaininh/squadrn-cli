package workspace

import (
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
)

// keepAdvisorVar keeps the advisor on in Claude Code after it turns off.
const keepAdvisorVar = "CLAUDE_CODE_ENABLE_DEPRECATED_ADVISOR"

// AdvisorProblem is workspace.advisor_deprecated when ws sets an advisor for Claude Code,
// which turns it off from January 5, 2027 (Claude Code docs, "Escalate hard decisions with the
// advisor tool"), else nil. A user who set the variable that keeps it knows already (ADR 0060).
func AdvisorProblem(ws profile.Workspace, getenv func(string) string) *msg.Error {
	if ws.Agent.Advisor == "" || len(ws.Pool(profile.AgentClaude)) == 0 || getenv(keepAdvisorVar) == "1" {
		return nil
	}
	return msg.New("workspace.advisor_deprecated", map[string]string{"workspace": ws.Name})
}
