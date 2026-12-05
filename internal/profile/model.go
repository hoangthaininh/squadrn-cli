package profile

// Model returns the model of tier t for account a: from [tier.claude.<plan>] for a Claude
// account, from [tier.codex] for a Codex one. ok is false when the profile names none.
func (p *Profile) Model(a Account, t Tier) (string, bool) {
	var models map[Tier]string
	switch a.Agent {
	case AgentClaude:
		models = p.Tiers.Claude[a.Plan]
	case AgentCodex:
		models = p.Tiers.Codex
	}
	m, ok := models[t]
	return m, ok && m != ""
}
