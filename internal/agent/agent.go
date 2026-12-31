// Package agent holds what every agent adapter shares: the Adapter interface, the types it
// uses, and where squadrn keeps each account's files.
package agent

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"time"

	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/secret"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// Install is an agent binary found on this machine.
type Install struct{ Path, Version string }

// AuthStatus is how an account is signed in, read without spending tokens.
type AuthStatus struct {
	LoggedIn bool
	Method   profile.Auth // empty when not signed in
	// Source is what the agent itself calls the sign-in: authMethod of claude auth status, or
	// "chatgpt" and "api_key" for Codex. It tells apart what Method, the profile's word,
	// does not (ADR 0064).
	Source string
	// What claude auth status adds; empty for Codex and when the agent leaves a field out.
	Email, Org string
	// Plan is the Claude subscription the sign-in is on, from subscriptionType: a plan of the
	// profile's list, such as team; empty when the agent leaves it out (ADR 0045).
	Plan      string
	ConfigDir string    // the configuration directory the agent actually uses
	Expires   time.Time // when the sign-in ends; zero when unknown
	// Unchecked marks a sign-in the agent takes without checking it: a token it is started
	// with. LoggedIn then says only that nothing else would be used instead (ADR 0078).
	Unchecked bool
}

// StartSecret is a secret the agent reads from a variable of its environment. It holds the
// reference, never the value: the value is read just before exec, so nothing that prints the
// environment squadrn sets can show it (ADR 0078, INV-6).
type StartSecret struct {
	Account string // whose it is, for the error when it is not there
	Var     string
	Ref     secret.Ref
}

// EnvVar is one variable the shim sets or unsets for an agent.
type EnvVar struct {
	Name  string
	Value *string // nil means unset
	// List puts Value first in a path list (":"-separated), keeping the entries the
	// variable already holds, so a user's own entries survive.
	List bool
	// Stale, for a List variable, is a folder whose entries are older values of this one,
	// such as the core plugins of another squadrn version; they are dropped.
	Stale string
}

// Set gives the variable name the value.
func Set(name, value string) EnvVar { return EnvVar{Name: name, Value: &value} }

// Unset removes the variable name.
func Unset(name string) EnvVar { return EnvVar{Name: name} }

// Host is what an adapter needs from the machine beyond the profile, gathered by the
// caller so that adapters hold no global state and Plan stays a pure function.
type Host struct {
	Home string // the user's home directory, absolute
	// Binary is the stable path of squadrn written into processWrapper, apiKeyHelper and
	// hooks: the one found on PATH, links not resolved, so a Homebrew upgrade keeps it valid.
	Binary string
	// Instructions is the profile's AGENTS.md, nil when the profile has none.
	Instructions []byte
	// Environ is the environment agent commands start from, before the account's variables.
	Environ []string
	// Find returns the agent's real binary, skipping squadrn's shims.
	Find func(name string) (string, error)
}

// Terminal is where an interactive agent command reads and writes.
type Terminal struct {
	In       io.Reader
	Out, Err io.Writer
}

// ErrUnsupported is returned by an adapter for a feature its agent does not have.
var ErrUnsupported = errors.New("not supported by this agent")

// Adapter hides every difference between agents (spec "Giao diện adapter"). Plan returns
// the files an account should have, every change a create; sync compares them with the
// manifest and the disk to decide what to create, modify or delete.
type Adapter interface {
	Name() string
	Detect(ctx context.Context) (Install, error)
	Env(a profile.Account, w profile.Workspace) []EnvVar
	Plan(a profile.Account, p profile.Profile) []state.Change
	LaunchArgs(a profile.Account, w profile.Workspace) []string
	// StartSecret is what a signs in with as the agent starts; false for every account that
	// signs in another way.
	StartSecret(a profile.Account) (StartSecret, bool)
	Login(ctx context.Context, a profile.Account, t Terminal) error
	Logout(ctx context.Context, a profile.Account, t Terminal) error
	Status(ctx context.Context, a profile.Account) (AuthStatus, error)
}

// AccountDir is the account's own directory, the value of the agent's AccountVar.
func AccountDir(dirs xdg.Dirs, a profile.Account) string {
	return filepath.Join(dirs.Data, "accounts", string(a.Agent), a.Name)
}

// AccountVar is the variable that names agent a's account directory: CLAUDE_CONFIG_DIR or
// CODEX_HOME.
func AccountVar(a profile.Agent) string {
	for _, v := range xdg.AccountVars {
		if v.Agent == string(a) {
			return v.Name
		}
	}
	return ""
}

// SettingsFile is the workspace layer of Claude Code settings, loaded with --settings.
func SettingsFile(dirs xdg.Dirs, workspace string) string {
	return filepath.Join(dirs.Data, "workspaces", workspace, "settings.json")
}

// CoreDir is the folder of plugins for one squadrn version: core/<version>/plugins.
func CoreDir(dirs xdg.Dirs, version string) string {
	return filepath.Join(dirs.Data, "core", version, "plugins")
}

// AccountNamed returns the name of the Claude account whose directory is configDir, and
// false when configDir is not one of squadrn's account directories.
func AccountNamed(dirs xdg.Dirs, configDir string) (string, bool) {
	return AccountOf(dirs, profile.AgentClaude, configDir)
}

// AccountOf is AccountNamed for an account of agent a.
func AccountOf(dirs xdg.Dirs, a profile.Agent, configDir string) (string, bool) {
	if configDir == "" {
		return "", false
	}
	clean := filepath.Clean(configDir)
	parent := filepath.Join(dirs.Data, "accounts", string(a))
	if filepath.Dir(clean) != parent {
		return "", false
	}
	return filepath.Base(clean), true
}

// ShimDir holds the links named after the agents that put the shim first on PATH.
func ShimDir(dirs xdg.Dirs) string {
	return filepath.Join(dirs.Data, "shims")
}
