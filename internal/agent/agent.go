// Package agent holds what every agent adapter shares: the Adapter interface, the types it
// uses, and where squadrn keeps each account's files.
package agent

import (
	"context"
	"errors"
	"io"
	"path/filepath"

	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// Install is an agent binary found on this machine.
type Install struct{ Path, Version string }

// AuthStatus is how an account is signed in, read without spending tokens.
type AuthStatus struct {
	LoggedIn bool
	Method   profile.Auth // empty when not signed in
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

// Terminal is where an interactive agent command reads and writes.
type Terminal struct {
	In       io.Reader
	Out, Err io.Writer
}

// ErrUnsupported is returned by an adapter for a feature its agent does not have.
var ErrUnsupported = errors.New("not supported by this agent")

// Adapter hides every difference between agents (spec "Giao diện adapter"). The shim needs
// only Name, Env and LaunchArgs; Detect, Plan, Login and Status come with the adapters'
// milestone, so no type implements the whole interface yet.
type Adapter interface {
	Name() string
	Detect(ctx context.Context) (Install, error)
	Env(a profile.Account, w profile.Workspace) []EnvVar
	Plan(a profile.Account, p profile.Profile) []state.Change
	LaunchArgs(a profile.Account, w profile.Workspace) []string
	Login(ctx context.Context, a profile.Account, t Terminal) error
	Status(ctx context.Context, a profile.Account) (AuthStatus, error)
}

// AccountDir is the account's own directory: CLAUDE_CONFIG_DIR or CODEX_HOME.
func AccountDir(dirs xdg.Dirs, a profile.Account) string {
	return filepath.Join(dirs.Data, "accounts", string(a.Agent), a.Name)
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
	if configDir == "" {
		return "", false
	}
	clean := filepath.Clean(configDir)
	parent := filepath.Join(dirs.Data, "accounts", string(profile.AgentClaude))
	if filepath.Dir(clean) != parent {
		return "", false
	}
	return filepath.Base(clean), true
}

// ShimDir holds the claude and codex links that put the shim first on PATH.
func ShimDir(dirs xdg.Dirs) string {
	return filepath.Join(dirs.Data, "shims")
}
