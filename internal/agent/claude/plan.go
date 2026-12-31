package claude

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/compat"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
)

const (
	fileMode = 0o600
	schema   = "https://json.schemastore.org/claude-code-settings.json"
)

// denyRules are the account's deny rules (spec "Cấu hình nền"). A Read rule also blocks
// Edit and Write on the same path. The secret-resolve rule keeps Claude from printing an
// API key into the transcript, with squadrn or sqd or any path in front (ADR 0029).
var denyRules = []string{"Read(.env*)", "Read(*.pem)", "Read(*.key)", "Bash(git push --force *)", "Bash(git push -f *)",
	"Bash(* internal secret-resolve *)"}

// Plan returns what sync writes for a Claude account: the managed keys of its settings.json,
// the Explore subagent of its plan, the ide link, with own_setup the links to the user's own
// setup, and the workspace layer of every workspace that uses it.
func (c *Claude) Plan(a profile.Account, p profile.Profile) []state.Change {
	dir := agent.AccountDir(c.dirs, a)
	changes := c.accountSettings(a, filepath.Join(dir, "settings.json"))
	changes = append(changes,
		state.Change{Action: state.ActionCreate, Path: filepath.Join(dir, "agents", "Explore.md"),
			Content: explore(p.TierModel(a, profile.TierFast)), Mode: fileMode, Account: a.Name},
		state.Change{Action: state.ActionCreate, Path: filepath.Join(dir, "ide"),
			Symlink: filepath.Join(c.host.Home, ".claude", "ide"), Account: a.Name},
	)
	changes = append(changes, c.ownSetup(a)...)
	names := make([]string, 0, len(p.Workspaces))
	for name, w := range p.Workspaces {
		if w.Default(profile.AgentClaude) == a.Name {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		changes = append(changes, state.Change{Action: state.ActionCreate, Path: agent.SettingsFile(c.dirs, name),
			Content: c.workspaceLayer(a, p, p.Workspaces[name]), Mode: fileMode, Account: a.Name})
	}
	return changes
}

// accountSettings is one change per managed key, and one per element of a list, so the
// manifest tracks each and sync never touches what the user added (spec "Khóa settings.json
// do sync quản lý"). A key ending in [] is one element of that list.
func (c *Claude) accountSettings(a profile.Account, path string) []state.Change {
	var changes []state.Change
	add := func(key string, value any) {
		changes = append(changes, state.Change{Action: state.ActionCreate, Path: path, JSONKey: key,
			Content: marshal(value, false), Mode: fileMode, Account: a.Name})
	}
	for _, r := range denyRules {
		add("permissions.deny[]", r)
	}
	add("permissions.disableBypassPermissionsMode", "disable")
	add("sandbox.enabled", true)
	if !a.OwnSetup {
		for _, p := range c.excludes() {
			add("claudeMdExcludes[]", p)
		}
	}
	add("processWrapper", c.processWrapper())
	add("crossSessionInbound", "refuse")
	add("isolatePeerMachines", true)
	add("disableDeepLinkRegistration", "disable")
	if a.Auth == profile.AuthAPIKey {
		add("apiKeyHelper", shellWord(c.host.Binary)+" internal secret-resolve "+shellWord(a.Name))
	}
	// Only offered: a statusLine of the user's own stays, and sqd usage has no readings for
	// that account then (ADR 0039).
	changes = append(changes, state.Change{Action: state.ActionCreate, Path: path, JSONKey: "statusLine",
		Content: marshal(c.statusLine(), false), Mode: fileMode, Account: a.Name, Preserve: true})
	return changes
}

// statusLineSetting is the statusLine key sync offers each Claude account.
type statusLineSetting struct {
	Type    string `json:"type"`
	Command string `json:"command"`
}

// statusLine runs this squadrn's statusline command by its stable path, through the shell
// as Claude Code runs it (Customize your status line). doctor reads it back the same way.
func (c *Claude) statusLine() statusLineSetting {
	return statusLineSetting{Type: "command", Command: shellWord(c.host.Binary) + " statusline"}
}

// excludes keeps the user's own instructions out of every workspace. claudeMdExcludes does
// not expand ~, so the paths are absolute.
func (c *Claude) excludes() []string {
	return []string{
		filepath.Join(c.host.Home, ".claude", "CLAUDE.md"),
		filepath.Join(c.host.Home, ".claude", "rules") + "/**",
	}
}

// processWrapper is read as a list of arguments, not by a shell; a path holding a space,
// a quote or a backslash is written as a JSON array inside the string (Corporate launcher).
func (c *Claude) processWrapper() string {
	if strings.ContainsAny(c.host.Binary, " \t\n\"'\\") {
		return string(marshal([]string{c.host.Binary, "internal", "launch"}, false))
	}
	return c.host.Binary + " internal launch"
}

// workspaceSettings is the workspace layer, in the order of the spec's sample.
type workspaceSettings struct {
	Schema              string            `json:"$schema"`
	Model               string            `json:"model,omitempty"`
	EffortLevel         string            `json:"effortLevel,omitempty"`
	AdvisorModel        string            `json:"advisorModel,omitempty"`
	Env                 map[string]string `json:"env,omitempty"`
	Permissions         permissions       `json:"permissions"`
	Sandbox             sandbox           `json:"sandbox"`
	ClaudeMdExcludes    []string          `json:"claudeMdExcludes,omitempty"`
	CrossSessionInbound string            `json:"crossSessionInbound,omitempty"`
}

type permissions struct {
	Allow                        []string `json:"allow,omitempty"`
	Deny                         []string `json:"deny"`
	DisableBypassPermissionsMode string   `json:"disableBypassPermissionsMode"`
}

type sandbox struct {
	Enabled bool     `json:"enabled"`
	Network *network `json:"network,omitempty"`
}

type network struct {
	AllowedDomains []string `json:"allowedDomains"`
}

// workspaceLayer is the file loaded with --settings: the workspace's own keys from its
// [workspace.<name>.agent] table and toolchain presets, plus a copy of the account's safety
// keys so the file stands alone (spec "Cấu hình agent theo workspace").
func (c *Claude) workspaceLayer(a profile.Account, p profile.Profile, w profile.Workspace) []byte {
	cfg := w.Agent
	s := workspaceSettings{
		Schema: schema,
		// The shim sets it too, but a background session has the environment of the account's one
		// background service, and so of the workspace whose session started that.
		Env:          map[string]string{"SQUADRN_WORKSPACE": w.Name},
		Model:        cfg.Model,
		EffortLevel:  cfg.Effort,
		AdvisorModel: cfg.Advisor,
		Permissions: permissions{
			Deny:                         slices.Clone(denyRules),
			DisableBypassPermissionsMode: "disable",
		},
		Sandbox:          sandbox{Enabled: true},
		ClaudeMdExcludes: c.excludes(),
	}
	for _, name := range w.Pool(profile.AgentClaude) {
		if p.Accounts[name].OwnSetup {
			s.ClaudeMdExcludes = nil // each other account of the pool still has them in its own file
		}
	}
	if s.Model == "" && cfg.Tier != "" {
		s.Model = p.TierModel(a, cfg.Tier)
	}
	if cfg.CodeMode {
		s.Env["CLAUDE_CODE_EXPERIMENTAL_CODE_MODE"] = "1"
	}
	if cfg.CrossSession {
		s.CrossSessionInbound = "accept"
	} else {
		// Keeps the agent from finding the machine's other sessions; SendMessage stays,
		// since it also reaches subagents and teammates (spec "Launcher").
		s.Permissions.Deny = append(s.Permissions.Deny, "ListAgents")
	}
	var domains []string
	for _, name := range cfg.Toolchains {
		tc, _ := compat.ToolchainNamed(name)
		s.Permissions.Allow = appendNew(s.Permissions.Allow, tc.Allow...)
		domains = appendNew(domains, tc.Domains...)
	}
	s.Permissions.Allow = appendNew(s.Permissions.Allow, cfg.Allow...)
	domains = appendNew(domains, cfg.Domains...)
	if len(domains) > 0 {
		s.Sandbox.Network = &network{AllowedDomains: domains}
	}
	return marshal(s, true)
}

// explore overrides the built-in Explore subagent with the plan's fast model, or leaves
// the model to Claude Code when the plan has none. Identity comes from the name field, and
// like the built-in it may not edit (Subagents).
func explore(model string) []byte {
	line := ""
	if model != "" {
		line = "model: " + model + "\n"
	}
	return []byte("---\n" +
		"name: Explore\n" +
		"description: Read-only codebase explorer. Use to find files, trace code paths and gather evidence before changes are proposed.\n" +
		line +
		"effort: low\n" +
		"disallowedTools: Edit, Write, NotebookEdit\n" +
		"---\n\n" +
		"Do not edit files. Trace the real execution path and cite files and symbols.\n")
}

// knownKey reports whether compat lists key as a settings.json key squadrn writes.
func knownKey(key string) bool {
	a, _ := compat.For("claude")
	return slices.Contains(a.SettingsKeys, key)
}

// appendNew appends the values not already in list, keeping their order.
func appendNew(list []string, values ...string) []string {
	for _, v := range values {
		if !slices.Contains(list, v) {
			list = append(list, v)
		}
	}
	return list
}

// marshal encodes v without escaping <, > and &; indented, it ends with a newline.
func marshal(v any, indent bool) []byte {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if indent {
		enc.SetIndent("", "  ")
	}
	if err := enc.Encode(v); err != nil {
		panic("claude: " + err.Error()) // only strings, bools and the types above
	}
	if !indent {
		return bytes.TrimSuffix(buf.Bytes(), []byte("\n"))
	}
	return buf.Bytes()
}

var plainWord = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)

// shellWord quotes s for /bin/sh, which runs apiKeyHelper, when it holds anything but
// plain characters.
func shellWord(s string) string {
	if plainWord.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
