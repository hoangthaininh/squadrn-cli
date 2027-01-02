package claude

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
)

// An adopted account is the user's own ~/.claude (ADR 0079). squadrn writes nothing there: what
// other accounts have in their settings.json comes with --settings, and processWrapper, which
// Claude Code does not take from there, comes from the environment.

// wrapperVar is processWrapper as a variable (Corporate launcher).
const wrapperVar = "CLAUDE_CODE_PROCESS_WRAPPER"

// adoptedEnv is what Env sets in place of the account folder. Claude Code keeps its macOS sign-in
// and .claude.json by whether CLAUDE_CONFIG_DIR is set, so it is unset, never ~/.claude.
func (c *Claude) adoptedEnv() []agent.EnvVar {
	vars := []agent.EnvVar{agent.Unset("CLAUDE_CONFIG_DIR"), agent.Unset("ANTHROPIC_CONFIG_DIR"), c.pluginVar()}
	if c.host.Binary != "" {
		vars = append(vars, agent.Set(wrapperVar, c.processWrapper()))
	}
	return vars
}

// OutsideEnv is what claude gets outside every workspace: nothing (INV-1), but for the agent view
// of an adopted account. That can start a session in a workspace, without its settings, and
// guard-workspace, in the core plugin, is what stops it there.
func (c *Claude) OutsideEnv(args []string, getenv func(string) string) []agent.EnvVar {
	if c.homes.Adopted == "" || len(args) == 0 || args[0] != "agents" || getenv("CLAUDE_CONFIG_DIR") != "" {
		return nil
	}
	return []agent.EnvVar{c.pluginVar()}
}

// adoptedPlan is Plan for an adopted account: files of squadrn's own, for a session outside
// every workspace and for each workspace whose pool has the account.
func (c *Claude) adoptedPlan(a profile.Account, p profile.Profile) []state.Change {
	file := func(path string, s workspaceSettings) state.Change {
		if s.CrossSessionInbound == "" {
			s.CrossSessionInbound = "refuse"
		}
		s.IsolatePeerMachines, s.DisableDeepLinkRegistration = true, "disable"
		if !c.host.OwnStatusLine {
			line := c.statusLine()
			s.StatusLine = &line
		}
		return state.Change{Action: state.ActionCreate, Path: path, Content: marshal(s, true), Mode: fileMode, Account: a.Name}
	}
	changes := []state.Change{file(c.homes.Outside(a), c.safetySettings(profile.SafetyFull))}
	for _, name := range workspaceNames(p, func(w profile.Workspace) bool {
		return slices.Contains(w.Pool(profile.AgentClaude), a.Name)
	}) {
		w := p.Workspaces[name]
		s := c.workspaceLayer(p.Accounts[w.Default(profile.AgentClaude)], p, w)
		s.ClaudeMdExcludes = nil // the user's own instructions are part of the account
		changes = append(changes, file(c.homes.Layer(a, name), s))
	}
	return changes
}

// HasStatusLine reports whether the user's own ~/.claude/settings.json under home sets a
// statusLine. It looks for that key and keeps nothing else of the file.
func HasStatusLine(home string) bool {
	data, err := os.ReadFile(filepath.Join(home, ".claude", "settings.json")) //nolint:gosec // the user's own settings
	if err != nil {
		return false
	}
	var s struct {
		StatusLine json.RawMessage `json:"statusLine"`
	}
	return json.Unmarshal(data, &s) == nil && len(s.StatusLine) > 0 && string(s.StatusLine) != "null"
}
