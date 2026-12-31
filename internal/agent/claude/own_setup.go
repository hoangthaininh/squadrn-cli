package claude

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
)

// ownParts are what of ~/.claude an account with own_setup shares, by a link of the same name:
// one to the folder, so what Claude Code adds there is the user's for every such account.
// agents is not among them: sync writes Explore.md into the account's, so each of the user's
// is linked by itself.
var ownParts = []string{"skills", "commands", "output-styles", "rules", "CLAUDE.md"}

const (
	ownAgents = "agents"
	exploreMD = "Explore.md"
)

// OwnSetup names what is in ~/.claude under home that an account sees only with own_setup.
// It looks at names, never into a file.
func OwnSetup(home string) []string {
	var found []string
	for _, part := range append([]string{ownAgents}, ownParts...) {
		path := filepath.Join(home, ".claude", part)
		fi, err := os.Stat(path)
		if err != nil {
			continue
		}
		if fi.IsDir() {
			if entries, _ := os.ReadDir(path); len(entries) == 0 {
				continue
			}
		}
		found = append(found, part)
	}
	return found
}

// ownSetup links the user's own skills, commands, output styles, rules, CLAUDE.md and
// subagents into the account's folder (ADR 0076). Nothing is copied. settings.json, hooks and
// plugins stay each account's own.
func (c *Claude) ownSetup(a profile.Account) []state.Change {
	if !a.OwnSetup { // an adopted account never gets here: it is that setup
		return nil
	}
	from, to := filepath.Join(c.host.Home, ".claude"), c.homes.Dir(a)
	var changes []state.Change
	link := func(rel string) {
		changes = append(changes, state.Change{Action: state.ActionCreate, Path: filepath.Join(to, rel),
			Symlink: filepath.Join(from, rel), Yield: true, Account: a.Name})
	}
	for _, part := range ownParts {
		if _, err := os.Stat(filepath.Join(from, part)); err == nil {
			link(part)
		}
	}
	entries, _ := os.ReadDir(filepath.Join(from, ownAgents)) // none is as good as empty
	for _, e := range entries {
		// On macOS explore.md is the same file as the Explore.md sync writes.
		if !strings.EqualFold(e.Name(), exploreMD) && e.Name()[0] != '.' {
			link(filepath.Join(ownAgents, e.Name()))
		}
	}
	return changes
}

// OwnMCPFile is where Claude Code keeps the MCP servers a user added for all projects. It may
// hold keys, so squadrn never opens it: with own_mcp Claude Code gets its path.
func OwnMCPFile(home string) string { return filepath.Join(home, ".claude.json") }

// ownMCP are the arguments that load those servers in an account with own_mcp. The = keeps the
// option, which takes several files, from taking the words after it.
func (c *Claude) ownMCP(a profile.Account) []string {
	if !a.OwnMcp || c.host.Home == "" || c.homes.Adopts(a) { // an adopted account has them already
		return nil
	}
	path := OwnMCPFile(c.host.Home)
	if _, err := os.Stat(path); err != nil {
		return nil // Claude Code would stop on a file that is not there
	}
	return []string{MCPConfigFlag + path}
}

// MCPConfigFlag starts the argument of ownMCP.
const MCPConfigFlag = "--mcp-config="
