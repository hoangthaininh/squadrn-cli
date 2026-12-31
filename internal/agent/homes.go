package agent

import (
	"path/filepath"

	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// Homes says where each account keeps its files on this machine; nothing else in squadrn builds
// the path of an account's folder. Dir is the folder the agent uses, Own the one squadrn makes
// and may delete. They differ for the adopted account, so a command that deletes must ask for
// Own, never Dir (ADR 0079).
type Homes struct {
	Dirs xdg.Dirs
	Home string // the user's home, where ~/.claude is
	// Adopted is the Claude account that is the user's own ~/.claude; empty for none.
	Adopted string
}

// Root holds every folder squadrn makes for an account: accounts/<agent>/<name>.
func (h Homes) Root() string { return filepath.Join(h.Dirs.Data, "accounts") }

// Own is the folder squadrn makes for a: the only one of a to clean up or delete.
func (h Homes) Own(a profile.Account) string {
	return filepath.Join(h.Root(), string(a.Agent), a.Name)
}

// Adopts reports whether a is the user's own ~/.claude. squadrn reads there no more than whether
// settings.json has a statusLine, and writes nothing.
func (h Homes) Adopts(a profile.Account) bool {
	return h.Adopted != "" && a.Agent == profile.AgentClaude && a.Name == h.Adopted
}

// Dir is the folder a's agent uses, with its sign-in, settings and sessions: the value of its
// AccountVar, which is unset for an adopted account.
func (h Homes) Dir(a profile.Account) string {
	if h.Adopts(a) {
		return filepath.Join(h.Home, ".claude")
	}
	return h.Own(a)
}

// Outside is the settings file with every safety rule for a session of a outside every
// workspace. It is there while a workspace with fewer rules shares a, and the account's own
// settings hold just the rules all its workspaces have (ADR 0080), and always for an adopted
// account, whose own settings hold none.
func (h Homes) Outside(a profile.Account) string { return filepath.Join(h.Own(a), "outside.json") }

// Layer is the settings file a session of a in workspace gets with --settings. An adopted account
// has one of its own, since the rules other accounts have in their settings.json go there too.
func (h Homes) Layer(a profile.Account, workspace string) string {
	if h.Adopts(a) {
		return filepath.Join(filepath.Dir(SettingsFile(h.Dirs, workspace)), "settings.adopted.json")
	}
	return SettingsFile(h.Dirs, workspace)
}

// Named returns the name of the account of ag whose folder is configDir, the value of ag's
// AccountVar in a session; false when squadrn knows no such account. An unset variable names the
// adopted account.
func (h Homes) Named(ag profile.Agent, configDir string) (string, bool) {
	if configDir == "" {
		return h.Adopted, ag == profile.AgentClaude && h.Adopted != ""
	}
	clean := filepath.Clean(configDir)
	if filepath.Dir(clean) != filepath.Join(h.Root(), string(ag)) {
		return "", false
	}
	return filepath.Base(clean), true
}
