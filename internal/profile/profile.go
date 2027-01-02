// Package profile reads, validates and appends tables to squadrn.toml, the profile that maps
// workspaces to accounts.
package profile

import (
	"strconv"
	"time"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/secret"
)

// MaxSchema is the newest profile schema this binary reads; it also reads the one before.
const MaxSchema = 1

// Agent names a coding agent, one of Agents.
type Agent string

// Auth is how an account signs in: "subscription", "api-key" or "wif".
type Auth string

// Tier is a capability level that maps to a model per plan: "fast", "balanced" or "deep".
type Tier string

// The values of Agent, Auth and Tier that a profile may use.
const (
	AgentClaude Agent = "claude"
	AgentCodex  Agent = "codex"

	AuthSubscription Auth = "subscription"
	AuthAPIKey       Auth = "api-key"
	AuthOAuthToken   Auth = "oauth-token" //nolint:gosec // the name of a sign-in: a token from claude setup-token (ADR 0078)
	AuthWIF          Auth = "wif"

	TierFast     Tier = "fast"
	TierBalanced Tier = "balanced"
	TierDeep     Tier = "deep"
)

// Agents are the coding agents squadrn runs, in the order it lists them. It is the one list:
// a new agent joins it with an adapter in workspace.Adapter, an entry in compat's agents.toml
// and its texts in msg, and tests check that each is there. Code that treats one agent
// apart names it, so that an agent added later gets no other one's behavior by default.
func Agents() []Agent { return []Agent{AgentClaude, AgentCodex} }

// NeedsSecret reports whether an account with this auth names a secret reference.
func (a Auth) NeedsSecret() bool { return a == AuthAPIKey || a == AuthOAuthToken }

// Account is one [account.<name>] table.
type Account struct {
	Name   string
	Agent  Agent
	Plan   string // Claude: pro | max | team | enterprise | api; Codex: optional
	Auth   Auth
	Secret secret.Ref // set only when Auth.NeedsSecret
	// SecretExpires is the day an oauth-token ends, as YYYY-MM-DD; empty: not noted.
	SecretExpires string
	Identity      string // email that claude auth status must report; empty: not checked
	OwnSetup      bool   // Claude: use the skills, agents and instructions of the user's ~/.claude
	OwnMcp        bool   // Claude: use the MCP servers the user added for all projects
}

// TokenEnd is SecretExpires as a time, the start of that day here; zero when not noted.
func (a Account) TokenEnd() time.Time {
	t, err := time.ParseInLocation(time.DateOnly, a.SecretExpires, time.Local)
	if err != nil {
		return time.Time{}
	}
	return t
}

// Gate is the optional [workspace.<name>.gate] table.
type Gate struct {
	Command string        // empty: no gate
	Timeout time.Duration // 0: [gate].default_timeout from config.toml
	Sandbox bool          // true unless the key is false; see GateBoxed
}

// Workspace is one [workspace.<name>] table.
type Workspace struct {
	Name string
	Dir  string // absolute, with ~ expanded
	// Pools holds, for each agent the workspace allows, every account it may use, the
	// default first: the key named after the agent holds one name or a list (ADR 0039).
	Pools map[Agent][]string
	// Pick is how the shim picks from the Claude pool when sqd use picked none: "" or
	// PickManual for the default, PickLeastUsed by the rate-limit readings (ADR 0046).
	Pick   string
	Policy string
	Client string // who owns the code; empty: not compared with the account's organization
	Gate   Gate
	Agent  AgentConfig

	canonicalDir string // Dir with symlinks resolved, computed by Load
}

// The values of a workspace's pick key (ADR 0046).
const (
	PickManual    = "manual"
	PickLeastUsed = "least-used"
)

var picks = []string{PickManual, PickLeastUsed}

// Pool returns the accounts ws may use for agent a, the default first; nil when ws does not
// allow a.
func (ws Workspace) Pool(a Agent) []string { return ws.Pools[a] }

// Default returns the default account of agent a in ws; empty when ws does not allow a.
func (ws Workspace) Default(a Agent) string {
	if pool := ws.Pools[a]; len(pool) > 0 {
		return pool[0]
	}
	return ""
}

// AccountNames returns the accounts of every pool of ws, in the order of Agents.
func (ws Workspace) AccountNames() []string {
	var names []string
	for _, a := range Agents() {
		names = append(names, ws.Pools[a]...)
	}
	return names
}

// SetAccount makes name the only account of agent a in ws, as sqd run --account does.
func (ws *Workspace) SetAccount(a Agent, name string) {
	pools := map[Agent][]string{a: {name}} // the map is shared with the profile: never written to
	for other, pool := range ws.Pools {
		if other != a {
			pools[other] = pool
		}
	}
	ws.Pools = pools
}

// AgentConfig is the optional [workspace.<name>.agent] table.
type AgentConfig struct {
	Toolchains   []string // pnpm | npm | yarn | bun | go | uv
	Tier         Tier     // main session model by tier when Model is empty
	Model        string   // alias or model name, opusplan included; empty: use Tier
	Effort       string   // low | medium | high | xhigh; empty: not set (ADR 0014)
	Advisor      string   // advisor model; empty: off
	CodeMode     bool     // experimental, off by default
	CrossSession bool     // lets the workspace's sessions message each other
	TrustRepos   bool     // claude -p loads what the repositories of the workspace bring (ADR 0087)
	Safety       Safety   // full | basic | off; empty: full (ADR 0080)
	Allow        []string // permission rules added to the preset
	Domains      []string // sandbox domains added to the preset
}

// Profile is a loaded and validated squadrn.toml.
type Profile struct {
	Schema     int
	Defaults   Defaults
	Accounts   map[string]Account
	Workspaces map[string]Workspace
	Tiers      Tiers // Claude by plan, Codex shared
}

// Defaults is the [defaults] table.
type Defaults struct {
	// SecretBackend is reserved: validated so older profiles stay valid, read by nothing.
	// Each secret reference names its own backend.
	SecretBackend string // pass | keychain | onepassword | env
}

// Tiers maps tiers to model names.
type Tiers struct {
	Claude map[string]map[Tier]string // [tier.claude.<plan>]
	Codex  map[Tier]string            // [tier.codex]
}

// Problem is one rule a profile breaks. Path is the TOML key path, such as
// "workspace.acme.claude", with control characters escaped; Message is a catalog sentence.
type Problem struct{ Path, Message string }

// ValidationError lists every problem of a profile, sorted by path. It unwraps to the
// profile.invalid catalog error.
type ValidationError struct{ Problems []Problem }

// Error returns the first line of profile.invalid.
func (e *ValidationError) Error() string { return e.Unwrap().Error() }

// Unwrap returns the profile.invalid error, so callers can render it like any coded error.
func (e *ValidationError) Unwrap() error {
	return msg.New("profile.invalid", map[string]string{"count": strconv.Itoa(len(e.Problems))})
}
