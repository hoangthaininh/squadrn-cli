package codex

import (
	"bytes"
	"path/filepath"
	"strconv"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
)

const (
	fileMode = 0o600
	managed  = "# Managed by squadrn. Regenerate with: sqd sync\n"
)

// Plan returns what sync writes into a Codex account's CODEX_HOME: its keys of config.toml, its
// hooks, the review profile, the explorer agent, and the profile's AGENTS.md when it has one (spec "Việc sqd
// sync làm với một tài khoản Codex"). Models come from [tier.codex]; without it no model is
// named and Codex uses its own default.
func (c *Codex) Plan(a profile.Account, _ profile.Profile) []state.Change {
	home := agent.AccountDir(c.dirs, a)
	file := func(rel string, content []byte) state.Change {
		return state.Change{Action: state.ActionCreate, Path: filepath.Join(home, rel), Content: content, Mode: fileMode, Account: a.Name}
	}
	changes := []state.Change{
		file("review.config.toml", c.review()),
		file(filepath.Join("agents", "explorer.toml"), c.explorer()),
	}
	// Codex writes its own state into config.toml, such as trusted projects and hooks, so
	// squadrn owns only its keys there (ADR 0071).
	seed := c.config()
	for _, k := range c.configKeys() {
		key := file("config.toml", k.value)
		key.JSONKey, key.Seed = k.name, seed
		changes = append(changes, key)
	}
	// One element of each event's list, so hooks the user keeps in the same file stay.
	for _, h := range c.hooks() {
		hook := file(HooksFile, h.json())
		hook.JSONKey = "hooks." + h.event + "[]"
		changes = append(changes, hook)
	}
	if c.host.Instructions != nil {
		changes = append(changes, file("AGENTS.md", bytes.Clone(c.host.Instructions)))
	}
	return changes
}

type configKey struct {
	name  string
	value []byte // JSON
}

// configKeys are the keys config writes, one by one; a test keeps the two the same.
func (c *Codex) configKeys() []configKey {
	text := func(s string) []byte { return []byte(strconv.Quote(s)) } // plain names: valid JSON
	var keys []configKey
	model := func(name string, tier profile.Tier) {
		if m, ok := c.tiers[tier]; ok {
			keys = append(keys, configKey{name, text(m)})
		}
	}
	model("model", profile.TierBalanced)
	keys = append(keys,
		configKey{"sandbox_mode", text("workspace-write")},
		configKey{"approval_policy", text("on-request")},
		configKey{"cli_auth_credentials_store", text("file")},
		configKey{"sandbox_workspace_write.network_access", []byte("false")})
	model("agents.default_subagent_model", profile.TierFast)
	return append(keys, configKey{"agents.default_subagent_reasoning_effort", text("medium")})
}

// config is config.toml as squadrn creates it. It sets sandbox and approvals here because a custom agent cannot set them itself.
func (c *Codex) config() []byte {
	var b bytes.Buffer
	b.WriteString(managed)
	c.model(&b, "model           = ", profile.TierBalanced)
	b.WriteString(`sandbox_mode    = "workspace-write"` + "\n")
	b.WriteString(`approval_policy = "on-request"` + "\n\n")
	b.WriteString("# Credentials stay in auth.json under this CODEX_HOME, one login per account.\n")
	b.WriteString(`cli_auth_credentials_store = "file"` + "\n\n")
	b.WriteString("[sandbox_workspace_write]\nnetwork_access = false\n\n")
	b.WriteString("[agents]\n")
	c.model(&b, "default_subagent_model            = ", profile.TierFast)
	b.WriteString(`default_subagent_reasoning_effort = "medium"` + "\n")
	return b.Bytes()
}

// review is the profile for cross-review: the whole session read-only, since a custom
// agent cannot make itself read-only.
func (c *Codex) review() []byte {
	var b bytes.Buffer
	b.WriteString(managed)
	b.WriteString("# Used with: codex --profile review\n")
	c.model(&b, "model                  = ", profile.TierBalanced)
	b.WriteString(`model_reasoning_effort = "high"` + "\n")
	b.WriteString(`sandbox_mode           = "read-only"` + "\n")
	b.WriteString(`approval_policy        = "on-request"` + "\n")
	return b.Bytes()
}

// explorer overrides the built-in explorer agent with the fast tier.
func (c *Codex) explorer() []byte {
	var b bytes.Buffer
	b.WriteString(managed)
	b.WriteString(`name        = "explorer"` + "\n")
	b.WriteString(`description = "Read-only codebase explorer that gathers evidence before changes are proposed."` + "\n")
	c.model(&b, "model                  = ", profile.TierFast)
	b.WriteString(`model_reasoning_effort = "medium"` + "\n")
	b.WriteString("developer_instructions = \"\"\"\nDo not edit files. Trace the real execution path and cite files and symbols.\n\"\"\"\n")
	return b.Bytes()
}

// model writes one model line for tier, with the tier named in a comment; nothing when the
// profile has no model for it. Model names are validated by profile, so strconv.Quote
// yields a valid TOML basic string.
func (c *Codex) model(b *bytes.Buffer, prefix string, tier profile.Tier) {
	m, ok := c.tiers[tier]
	if !ok {
		return
	}
	b.WriteString(prefix + strconv.Quote(m) + "   # tier.codex." + string(tier) + "\n")
}
