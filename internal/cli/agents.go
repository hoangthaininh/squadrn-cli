package cli

import (
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
)

// agentTexts are the words the commands use for one agent.
type agentTexts struct {
	Product string // the agent's own name
	Short   string // its name in "a <name> account"
	Column  string // header of its column in a table
	Row     string // label of its row in a table
	AddFlag string // help of the flag of sqd workspace add that names its account
}

// textsOf returns the words for agent a. Every agent of profile.Agents has a case, which a
// test checks: msg takes only literal keys, so they cannot be built from the name.
func textsOf(a profile.Agent) agentTexts {
	switch a {
	case profile.AgentClaude:
		return agentTexts{
			Product: msg.Text("complete.agent.claude", nil), Short: msg.Text("agent.short.claude", nil), Column: msg.Text("field.claude", nil),
			Row: msg.Text("field.row.claude", nil), AddFlag: msg.Text("help.flag.claude", nil),
		}
	case profile.AgentCodex:
		return agentTexts{
			Product: msg.Text("complete.agent.codex", nil), Short: msg.Text("agent.short.codex", nil), Column: msg.Text("field.codex", nil),
			Row: msg.Text("field.row.codex", nil), AddFlag: msg.Text("help.flag.codex", nil),
		}
	}
	return agentTexts{}
}

// agentNames are the names of the agents, as typed in a command.
func agentNames() []string {
	names := make([]string, 0, len(profile.Agents()))
	for _, a := range profile.Agents() {
		names = append(names, string(a))
	}
	return names
}
