// Package compat holds what squadrn has verified about each agent and the presets of each
// toolchain, embedded in the binary from agents.toml and toolchains.toml so that a fact
// changes in one data file, not in code.
package compat

import (
	_ "embed"
	"slices"
	"strconv"
	"strings"
	"sync"

	toml "github.com/pelletier/go-toml/v2"
)

var (
	//go:embed agents.toml
	agentsTOML []byte
	//go:embed toolchains.toml
	toolchainsTOML []byte
)

// Agent is the verified data of one agent.
type Agent struct {
	InstallURL   string   `toml:"install_url"`
	MinVersion   string   `toml:"min_version"` // oldest release tested with this squadrn
	MaxVersion   string   `toml:"max_version"` // newest release tested with this squadrn
	NonSession   []string `toml:"non_session"` // first arguments that never open a session
	Session      []string `toml:"session"`     // subcommands that open one, whatever a help cache says
	SettingsKeys []string `toml:"settings_keys"`
	Models       Models   `toml:"models"`
}

// Models are the model aliases an agent accepts, by where they may appear.
type Models struct {
	Tier        []string `toml:"tier"`         // tier tables and subagent model fields
	Session     []string `toml:"session"`      // accepted by the model setting on top of Tier
	LongContext []string `toml:"long_context"` // may carry the [1m] suffix
	Advisor     []string `toml:"advisor"`
}

// Toolchain is the preset of one toolchain.
type Toolchain struct {
	Name      string   `toml:"name"`
	Lockfiles []string `toml:"lockfiles"`
	Allow     []string `toml:"allow"`
	Gate      string   `toml:"gate"` // suggested by workspace add, never run implicitly
	Domains   []string `toml:"domains"`
}

var agents = sync.OnceValue(func() map[string]Agent {
	var m map[string]Agent
	if err := toml.Unmarshal(agentsTOML, &m); err != nil {
		panic("compat: agents.toml is invalid: " + err.Error()) // caught by TestAgents_Parse
	}
	return m
})

var toolchains = sync.OnceValue(func() []Toolchain {
	var f struct {
		Toolchain []Toolchain `toml:"toolchain"`
	}
	if err := toml.Unmarshal(toolchainsTOML, &f); err != nil {
		panic("compat: toolchains.toml is invalid: " + err.Error()) // caught by the toolchain tests
	}
	return f.Toolchain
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

// Tested reports whether version, such as "2.1.337", lies in the tested range. An
// unreadable version is not tested.
func (a Agent) Tested(version string) bool {
	v, ok := ParseVersion(version)
	lo, okLo := ParseVersion(a.MinVersion)
	hi, okHi := ParseVersion(a.MaxVersion)
	return ok && okLo && okHi && v.Compare(lo) >= 0 && v.Compare(hi) <= 0
}

// ToolchainNames lists the toolchains in the order of toolchains.toml.
func ToolchainNames() []string {
	names := make([]string, 0, len(toolchains()))
	for _, tc := range toolchains() {
		names = append(names, tc.Name)
	}
	return names
}

// ToolchainNamed returns the preset of the toolchain named name.
func ToolchainNamed(name string) (Toolchain, bool) {
	i := slices.IndexFunc(toolchains(), func(tc Toolchain) bool { return tc.Name == name })
	if i < 0 {
		return Toolchain{}, false
	}
	return toolchains()[i], true
}

// Version is a release number major.minor.patch.
type Version struct{ Major, Minor, Patch int }

// ParseVersion reads "major.minor.patch": three decimal numbers without leading zeros, and
// nothing else, so a pre-release never passes for a release.
func ParseVersion(s string) (Version, bool) {
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return Version{}, false
	}
	var n [3]int
	for i, p := range parts {
		if p == "" || (len(p) > 1 && p[0] == '0') || strings.TrimLeft(p, "0123456789") != "" {
			return Version{}, false
		}
		v, err := strconv.Atoi(p)
		if err != nil {
			return Version{}, false
		}
		n[i] = v
	}
	return Version{n[0], n[1], n[2]}, true
}

// Compare returns -1, 0 or +1 as v is older than, equal to or newer than w.
func (v Version) Compare(w Version) int {
	for _, d := range [3]int{v.Major - w.Major, v.Minor - w.Minor, v.Patch - w.Patch} {
		if d != 0 {
			if d < 0 {
				return -1
			}
			return 1
		}
	}
	return 0
}
