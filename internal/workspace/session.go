package workspace

import (
	"path/filepath"
	"slices"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
)

// CheckSession reports whether a Claude Code session may work in dir (INV-10). The account
// that owns CLAUDE_CONFIG_DIR must be one of the Claude pool of dir's workspace: not only the
// one picked now, so a session started before sqd use switched account keeps working
// (ADR 0039). When the session
// carries SQUADRN_WORKSPACE, set by the shim and inherited by every process the session
// starts, it must also name dir's workspace, since workspaces may share an account. The
// variable alone is not enough: any process can set it, so it never vouches for an account
// (ADR 0036). A directory in no workspace belongs to no one to protect. The launcher and the
// guard-workspace hook share this rule; a refusal is launch.wrong_workspace.
func (m Machine) CheckSession(dir string, getenv func(string) string) error {
	ws, ok := m.Resolve(dir)
	if !ok {
		return nil
	}
	refuse := func(current string) error {
		return msg.New("launch.wrong_workspace", map[string]string{"dir": dir, "target": ws.Name, "current": current})
	}
	if current := getenv("SQUADRN_WORKSPACE"); current != "" && current != ws.Name {
		return refuse(current)
	}
	owner := m.accountOf(getenv("CLAUDE_CONFIG_DIR"))
	if !slices.Contains(m.claudePool(ws), owner) {
		return refuse(owner)
	}
	return nil
}

// claudePool is every Claude account ws may use; a workspace built in code with only a
// default has that one.
func (m Machine) claudePool(ws profile.Workspace) []string {
	if pool := ws.Pool(profile.AgentClaude); len(pool) > 0 {
		return pool
	}
	if acct, ok := m.Account(ws, profile.AgentClaude); ok {
		return []string{acct.Name}
	}
	return nil
}

// accountOf names the session's account for a refusal: the squadrn account of configDir,
// else the directory itself, or "~/.claude", Claude Code's default, when it is unset.
func (m Machine) accountOf(configDir string) string {
	if name, ok := agent.AccountNamed(m.Dirs, configDir); ok {
		return name
	}
	if configDir == "" {
		return msg.Text("field.default_config_dir", nil)
	}
	return filepath.Clean(configDir)
}
