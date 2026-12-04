// Package profile reads, validates and appends to squadrn.toml, the declarative profile that
// maps workspaces (directory trees) to agent accounts.
package profile

import (
	"strconv"
	"time"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/secret"
)

// MaxSchema is the newest profile schema this binary reads.
const MaxSchema = 1

// MinSchema is the oldest schema this squadrn still reads.
const MinSchema = 1

// Agent is a supported coding agent.
type Agent string

// Agents.
const (
	AgentClaude Agent = "claude"
	AgentCodex  Agent = "codex"
)

// Auth is how an account signs in.
type Auth string

// Sign-in methods.
const (
	AuthSubscription Auth = "subscription"
	AuthAPIKey       Auth = "api-key"
	AuthWIF          Auth = "wif"
)

// Tier is a capability level that maps to a model per plan.
type Tier string

// Tiers.
const (
	TierFast     Tier = "fast"
	TierBalanced Tier = "balanced"
	TierDeep     Tier = "deep"
)

// Account is one [account.<name>] table.
type Account struct {
	Name     string
	Agent    Agent
	Plan     string // Claude: pro | max | team | enterprise | api; Codex: optional
	Auth     Auth
	Secret   secret.Ref // set only when Auth is api-key
	Identity string     // email claude auth status must report; empty: not checked
}

// Gate overrides the typecheck gate of a workspace.
type Gate struct {
	Command string        // empty: the project's own "typecheck" script
	Timeout time.Duration // 0: [gate].default_timeout from config.toml
}

// Workspace is one [workspace.<name>] table.
type Workspace struct {
	Name   string
	Dir    string // absolute, ~ expanded
	Claude string // account name; empty: the agent is not allowed here
	Codex  string
	Policy string
	Client string // who owns the code here; empty: not compared with the account's owner
	Gate   Gate
	Agent  AgentConfig
}

// AgentConfig is [workspace.<name>.agent], the per-project agent settings.
type AgentConfig struct {
	Toolchains   []string // pnpm | npm | yarn | bun | go | uv
	Tier         Tier     // main session model by tier when Model is empty
	Model        string   // alias or model name, opusplan included; empty: use Tier
	Effort       string   // low | medium | high | xhigh | max; empty: not set
	Advisor      string   // advisor model; empty: off
	CodeMode     bool     // experimental, off by default
	CrossSession bool     // let this workspace's sessions message each other
	Allow        []string // permission rules added to the presets
	Domains      []string // sandbox domains added to the presets
}

// Profile is a validated squadrn.toml.
type Profile struct {
	Schema     int
	Defaults   Defaults
	Accounts   map[string]Account
	Workspaces map[string]Workspace
	Tiers      Tiers // Claude per plan, Codex shared

	canonical map[string]string // workspace name to its canonical directory
}

// Defaults is the [defaults] table.
type Defaults struct {
	SecretBackend string // pass | keychain | onepassword | env
}

// Tiers maps capability levels to models.
type Tiers struct {
	Claude map[string]map[Tier]string // [tier.claude.<plan>]
	Codex  map[Tier]string            // [tier.codex]
}

// Problem is one rule a profile breaks; Path is the dotted key, such as
// "workspace.acme.claude", or empty for the file as a whole.
type Problem struct{ Path, Message string }

// ValidationError lists every problem of a profile, sorted by path; Load does not stop at
// the first one. It unwraps to profile.invalid, so the printer shows its code.
type ValidationError struct{ Problems []Problem }

func (e *ValidationError) Error() string { return e.code().Error() }

// Unwrap returns profile.invalid with the number of problems.
func (e *ValidationError) Unwrap() error { return e.code() }

func (e *ValidationError) code() *msg.Error {
	return msg.New("profile.invalid", map[string]string{"count": strconv.Itoa(len(e.Problems))})
}
