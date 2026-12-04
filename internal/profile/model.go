package profile

// Model returns the model for tier t on account a: [tier.claude.<plan>] for Claude
// accounts, [tier.codex] for Codex. It reports false when the profile names none.
func (p *Profile) Model(a Account, t Tier) (string, bool) {
	var table map[Tier]string
	switch a.Agent {
	case AgentClaude:
		table = p.Tiers.Claude[a.Plan]
	case AgentCodex:
		table = p.Tiers.Codex
	}
	m, ok := table[t]
	return m, ok
}
