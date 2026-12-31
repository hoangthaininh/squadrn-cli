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
	Ceiling      string   `toml:"ceiling"`     // first release accepted only with --force
	NonSession   []string `toml:"non_session"` // first arguments that never open a session
	Session      []string `toml:"session"`     // subcommands that open one, whatever a help cache says
	Server       []string `toml:"server"`      // subcommands that serve sessions, settings after their name
	NoSignIn     []string `toml:"no_sign_in"`  // commands that work signed out: a first word, or the first two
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

// For returns the data of the agent named name, one of profile.Agents.
func For(name string) (Agent, bool) {
	a, ok := agents()[name]
	return a, ok
}

// IsSession reports whether arg, the first argument after the agent's name, is a subcommand
// known to open a session.
func (a Agent) IsSession(arg string) bool {
	return slices.Contains(a.Session, arg)
}

// IsServer reports whether arg, the first argument after the agent's name, starts a server for
// sessions, which takes the settings of those sessions after its own name.
func (a Agent) IsServer(arg string) bool {
	return slices.Contains(a.Server, arg)
}

// IsNonSession reports whether arg, the first argument after the agent's name, runs a
// command that opens no session.
func (a Agent) IsNonSession(arg string) bool {
	return slices.Contains(a.NonSession, arg)
}

// WorksSignedOut reports whether args run a command that must work without a sign-in, such as
// the one that makes a new token (ADR 0078).
func (a Agent) WorksSignedOut(args []string) bool {
	if len(args) == 0 {
		return false
	}
	return slices.Contains(a.NoSignIn, args[0]) ||
		len(args) > 1 && slices.Contains(a.NoSignIn, args[0]+" "+args[1])
}

// Fit is where an agent version stands against the agent's tested range and ceiling.
type Fit int

// The places a version can have, from the one sync and doctor accept silently on.
const (
	FitTested     Fit = iota // a release from MinVersion to MaxVersion
	FitAccepted              // newer than MaxVersion, or a pre-release, but below Ceiling
	FitOlder                 // older than MinVersion
	FitNewer                 // Ceiling or newer
	FitUnreadable            // not a version at all
)

// Fit places version, such as "2.1.337" or "2.1.340-beta.1", against the tested range and
// the ceiling. A pre-release counts as the release it leads to, except that it is never
// tested and that a pre-release of MinVersion comes before it.
func (a Agent) Fit(version string) Fit {
	v, pre, ok := parseRelease(version)
	lo, okLo := ParseVersion(a.MinVersion)
	hi, okHi := ParseVersion(a.MaxVersion)
	top, okTop := ParseVersion(a.Ceiling)
	switch {
	case !ok || !okLo || !okHi || !okTop:
		return FitUnreadable
	case v.Compare(lo) < 0 || (pre && v.Compare(lo) == 0):
		return FitOlder
	case v.Compare(top) >= 0:
		return FitNewer
	case pre || v.Compare(hi) > 0:
		return FitAccepted
	}
	return FitTested
}

// parseRelease reads a version with an optional pre-release or build suffix after a "-"
// or a "+", and reports whether it had one.
func parseRelease(s string) (v Version, pre, ok bool) {
	base, suffix, found := strings.Cut(s, "-")
	if !found {
		base, suffix, found = strings.Cut(s, "+")
	}
	if found && suffix == "" {
		return Version{}, false, false
	}
	v, ok = ParseVersion(base)
	return v, found, ok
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

// HighestCeiling is the furthest ceiling ADR 0032 allows an agent tested up to v: the next minor
// release from 1.0 on, five minors ahead for 0.x, where most releases are a new minor.
func (v Version) HighestCeiling() Version {
	if v.Major == 0 {
		return Version{0, v.Minor + 5, 0}
	}
	return Version{v.Major, v.Minor + 1, 0}
}

// String is the release number as agents write it, such as 2.1.358.
func (v Version) String() string {
	return strconv.Itoa(v.Major) + "." + strconv.Itoa(v.Minor) + "." + strconv.Itoa(v.Patch)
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
