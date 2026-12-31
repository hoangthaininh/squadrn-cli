package agent

import (
	"path/filepath"

	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// Homes says where each account keeps its files on this machine; nothing else in squadrn builds
// the path of an account's folder. Dir is the folder the agent uses, Own the one squadrn made
// and may delete. They are the same today and are asked for apart all the same, so that a
// command that deletes is never handed a folder of the user's (ADR 0079).
type Homes struct{ Dirs xdg.Dirs }

// Root holds every folder squadrn makes for an account: accounts/<agent>/<name>.
func (h Homes) Root() string { return filepath.Join(h.Dirs.Data, "accounts") }

// Own is the folder squadrn makes for a: the only one of a to clean up or delete.
func (h Homes) Own(a profile.Account) string {
	return filepath.Join(h.Root(), string(a.Agent), a.Name)
}

// Dir is the folder a's agent uses, with its sign-in, settings and sessions: the value of its
// AccountVar.
func (h Homes) Dir(a profile.Account) string { return h.Own(a) }

// Outside is the settings file with every safety rule for a session of a outside every
// workspace. It is there only while a workspace with fewer rules shares a, and the account's own
// settings hold just the rules all its workspaces have (ADR 0080).
func (h Homes) Outside(a profile.Account) string { return filepath.Join(h.Own(a), "outside.json") }

// Named returns the name of the account of ag whose folder is configDir, the value of ag's
// AccountVar in a session; false when squadrn knows no such account.
func (h Homes) Named(ag profile.Agent, configDir string) (string, bool) {
	if configDir == "" {
		return "", false
	}
	clean := filepath.Clean(configDir)
	if filepath.Dir(clean) != filepath.Join(h.Root(), string(ag)) {
		return "", false
	}
	return filepath.Base(clean), true
}
