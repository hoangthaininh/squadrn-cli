// Package compat holds what squadrn has verified about each agent, embedded in the binary
// from agents.toml so that a fact changes in one data file, not in code.
package compat

import (
	_ "embed"
	"slices"
	"sync"

	toml "github.com/pelletier/go-toml/v2"
)

//go:embed agents.toml
var agentsTOML []byte

// Agent is the verified data of one agent.
type Agent struct {
	InstallURL string   `toml:"install_url"`
	NonSession []string `toml:"non_session"` // first arguments that never open a session
	Session    []string `toml:"session"`     // subcommands that open one, whatever a help cache says
}

var agents = sync.OnceValue(func() map[string]Agent {
	var m map[string]Agent
	if err := toml.Unmarshal(agentsTOML, &m); err != nil {
		panic("compat: agents.toml is invalid: " + err.Error()) // caught by TestAgents_Parse
	}
	return m
})

// For returns the data of the agent named name ("claude" or "codex").
func For(name string) (Agent, bool) {
	a, ok := agents()[name]
	return a, ok
}

// IsSession reports whether arg, the first argument after the agent's name, is a subcommand
// known to open a session.
func (a Agent) IsSession(arg string) bool {
	return slices.Contains(a.Session, arg)
}

// IsNonSession reports whether arg, the first argument after the agent's name, runs a
// command that opens no session.
func (a Agent) IsNonSession(arg string) bool {
	return slices.Contains(a.NonSession, arg)
}
