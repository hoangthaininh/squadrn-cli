// Package claude is the Claude Code adapter.
package claude

import (
	"path/filepath"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
)

// Claude is the adapter for one machine's directories and one squadrn version.
type Claude struct {
	homes   agent.Homes
	version string
	host    agent.Host
}

// New returns the adapter; version names the core plugin folder of the running binary.
func New(homes agent.Homes, version string, host agent.Host) *Claude {
	return &Claude{homes: homes, version: version, host: host}
}

// Name is the agent's command name.
func (c *Claude) Name() string { return string(profile.AgentClaude) }

// tokenVar holds a token from claude setup-token.
const tokenVar = "CLAUDE_CODE_OAUTH_TOKEN" //nolint:gosec // the name of a variable, not a token

// credentialVars choose where Claude Code gets credentials, ahead of the subscription login
// kept in CLAUDE_CONFIG_DIR (Authentication; WIF reference). A variable set to "" still
// takes its place, so they are unset, never emptied.
var credentialVars = []string{
	"CLAUDE_CODE_USE_BEDROCK", "CLAUDE_CODE_USE_VERTEX", "CLAUDE_CODE_USE_FOUNDRY",
	"ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_API_KEY", tokenVar, "ANTHROPIC_PROFILE",
	"ANTHROPIC_FEDERATION_RULE_ID", "ANTHROPIC_ORGANIZATION_ID", "ANTHROPIC_SERVICE_ACCOUNT_ID",
	"ANTHROPIC_WORKSPACE_ID", "ANTHROPIC_IDENTITY_TOKEN", "ANTHROPIC_IDENTITY_TOKEN_FILE",
}

// wifVars are set by the CI job for Workload Identity Federation; none is a secret.
var wifVars = map[string]bool{
	"ANTHROPIC_FEDERATION_RULE_ID": true, "ANTHROPIC_ORGANIZATION_ID": true,
	"ANTHROPIC_SERVICE_ACCOUNT_ID": true, "ANTHROPIC_WORKSPACE_ID": true,
	"ANTHROPIC_IDENTITY_TOKEN_FILE": true,
}

// Env points Claude Code at the account's directories and the core plugin of this version,
// and unsets every credential variable the account's auth does not use. The token of an
// oauth-token account is unset here too: sqd env and sqd which print these, so StartSecret
// names it instead.
func (c *Claude) Env(a profile.Account, _ profile.Workspace) []agent.EnvVar {
	dir := c.homes.Dir(a)
	vars := []agent.EnvVar{
		agent.Set("CLAUDE_CONFIG_DIR", dir),
		agent.Set("ANTHROPIC_CONFIG_DIR", filepath.Join(dir, "anthropic")),
		c.pluginVar(),
	}
	if c.homes.Adopts(a) {
		vars = c.adoptedEnv()
	}
	for _, name := range credentialVars {
		if a.Auth == profile.AuthWIF && wifVars[name] {
			continue
		}
		vars = append(vars, agent.Unset(name))
	}
	return vars
}

// pluginVar points Claude Code at the core plugin of this version.
func (c *Claude) pluginVar() agent.EnvVar {
	return agent.EnvVar{Name: "CLAUDE_CODE_PLUGIN_DIRS", Value: ptr(agent.CoreDir(c.homes.Dirs, c.version)), List: true,
		Stale: filepath.Join(c.homes.Dirs.Data, "core")}
}

// StartSecret is the token of an oauth-token account.
func (c *Claude) StartSecret(a profile.Account) (agent.StartSecret, bool) {
	if a.Auth != profile.AuthOAuthToken || a.Secret == "" {
		return agent.StartSecret{}, false
	}
	return agent.StartSecret{Account: a.Name, Var: tokenVar, Ref: a.Secret}, true
}

// LaunchArgs loads the workspace layer of settings for a session, and the user's own MCP
// servers in an account with own_mcp.
func (c *Claude) LaunchArgs(a profile.Account, w profile.Workspace) []string {
	args := c.ownMCP(a)
	if w.Name != "" { // sqd run --account outside every workspace has no layer of settings
		args = append(args, "--settings", c.homes.Layer(a, w.Name)) // else see workspace.Machine.SettingsFile
	}
	return args
}

func ptr(s string) *string { return &s }
