// Package codex is the Codex adapter.
package codex

import (
	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// Codex is the adapter for one machine's directories and the profile's Codex tiers.
type Codex struct {
	dirs  xdg.Dirs
	tiers map[profile.Tier]string
	host  agent.Host
}

// New returns the adapter; tiers is the profile's [tier.codex] table, which may be nil.
func New(dirs xdg.Dirs, tiers map[profile.Tier]string, host agent.Host) *Codex {
	return &Codex{dirs: dirs, tiers: tiers, host: host}
}

// Name is the agent's command name.
func (c *Codex) Name() string { return string(profile.AgentCodex) }

// Env points Codex at the account's CODEX_HOME. Codex reads a key and an access token from
// CODEX_API_KEY and CODEX_ACCESS_TOKEN (Environment variables), which would override the
// account's login, so both are unset; the WIF variables are kept only for a wif account.
func (c *Codex) Env(a profile.Account, _ profile.Workspace) []agent.EnvVar {
	vars := []agent.EnvVar{
		agent.Set("CODEX_HOME", agent.AccountDir(c.dirs, a)),
		agent.Unset("CODEX_API_KEY"),
		agent.Unset("CODEX_ACCESS_TOKEN"),
	}
	if a.Auth != profile.AuthWIF {
		vars = append(vars, agent.Unset("OPENAI_FEDERATION_RULE_ID"), agent.Unset("OPENAI_IDENTITY_TOKEN_FILE"))
	}
	return vars
}

// StartSecret is none: Codex keeps its own sign-in.
func (c *Codex) StartSecret(profile.Account) (agent.StartSecret, bool) {
	return agent.StartSecret{}, false
}

// LaunchArgs overrides the model when the workspace sets agent.tier; the value is a TOML
// string, as -c expects.
func (c *Codex) LaunchArgs(_ profile.Account, w profile.Workspace) []string {
	if w.Agent.Tier == "" {
		return nil
	}
	model, ok := c.tiers[w.Agent.Tier]
	if !ok {
		return nil
	}
	return []string{"-c", `model="` + model + `"`}
}
