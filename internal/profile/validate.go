package profile

import (
	"cmp"
	"maps"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/secret"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// maxGateTimeout is the timeout of the core plugin's Stop hook, which runs the gate.
const maxGateTimeout = 180 * time.Second

var (
	nameRe   = regexp.MustCompile(`^[a-z][a-z0-9-]{1,31}$`)
	emailRe  = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
	modelRe  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._\[\]-]*$`)
	claudeRe = regexp.MustCompile(`^claude-[a-z0-9][a-z0-9.-]*$`)
	domainRe = regexp.MustCompile(`^(\*\.)?[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?)*$`)
	ruleRe   = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9_-]*)(\((.+)\))?$`)
)

var (
	agents         = []string{string(AgentClaude), string(AgentCodex)}
	auths          = []string{string(AuthSubscription), string(AuthAPIKey), string(AuthWIF)}
	claudePlans    = []string{"pro", "max", "team", "enterprise", "api"}
	tiers          = []string{string(TierFast), string(TierBalanced), string(TierDeep)}
	efforts        = []string{"low", "medium", "high", "xhigh", "max"}
	toolchains     = []string{"pnpm", "npm", "yarn", "bun", "go", "uv"} // M5 reads them from compat
	secretBackends = []string{"pass", "keychain", "onepassword", "env"}
	tierAliases    = []string{"haiku", "sonnet", "opus", "fable", "best"}
)

type validator struct {
	home     string
	problems []Problem
}

// add records a problem. The path holds table names from the file, so it is escaped like
// every other value from the user.
func (v *validator) add(path, message string) {
	v.problems = append(v.problems, Problem{Path: msg.Escape(path), Message: message})
}

func (v *validator) err() *ValidationError {
	slices.SortStableFunc(v.problems, func(a, b Problem) int {
		return cmp.Or(strings.Compare(a.Path, b.Path), strings.Compare(a.Message, b.Message))
	})
	return &ValidationError{Problems: slices.Compact(v.problems)}
}

func (v *validator) profile(raw *rawProfile) *Profile {
	p := &Profile{
		Accounts:   map[string]Account{},
		Workspaces: map[string]Workspace{},
		Tiers:      Tiers{Claude: map[string]map[Tier]string{}, Codex: map[Tier]string{}},
		canonical:  map[string]string{},
	}
	v.schema(raw.Schema, p)
	p.Defaults.SecretBackend = cmp.Or(raw.Defaults.SecretBackend, defaultSecretBackend())
	v.oneOf("defaults.secret_backend", p.Defaults.SecretBackend, secretBackends)
	for _, name := range slices.Sorted(maps.Keys(raw.Account)) {
		p.Accounts[name] = v.account(name, raw.Account[name])
	}
	v.tiers(raw.Tier, p)
	for _, name := range slices.Sorted(maps.Keys(raw.Account)) {
		a := p.Accounts[name]
		if a.Agent == AgentClaude && slices.Contains(claudePlans, a.Plan) && p.Tiers.Claude[a.Plan] == nil {
			v.add("account."+name+".plan", msg.Text("profile.problem.no_tier", map[string]string{"plan": a.Plan}))
		}
	}
	for _, name := range slices.Sorted(maps.Keys(raw.Workspace)) {
		p.Workspaces[name] = v.workspace(name, raw.Workspace[name], p)
	}
	v.sameDirs(p)
	return p
}

// defaultSecretBackend is the platform's own store: Keychain on macOS, pass elsewhere.
func defaultSecretBackend() string {
	if runtime.GOOS == "darwin" {
		return "keychain"
	}
	return "pass"
}

func (v *validator) schema(s *int, p *Profile) {
	switch {
	case s == nil:
		v.add("schema", msg.Text("profile.problem.required", nil))
	case *s > MaxSchema:
		v.add("schema", msg.Text("profile.problem.schema_newer", map[string]string{"schema": strconv.Itoa(*s)}))
	case *s < MinSchema:
		v.add("schema", msg.Text("profile.problem.schema_old", map[string]string{"schema": strconv.Itoa(*s), "supported": strconv.Itoa(MaxSchema)}))
	default:
		p.Schema = *s
	}
}

func (v *validator) name(path, name string) {
	if !nameRe.MatchString(name) {
		v.add(path, msg.Text("profile.problem.name", map[string]string{"name": name}))
	}
}

func (v *validator) required(path, value string) bool {
	if value == "" {
		v.add(path, msg.Text("profile.problem.required", nil))
		return false
	}
	return true
}

func (v *validator) oneOf(path, value string, choices []string) bool {
	if !slices.Contains(choices, value) {
		v.add(path, msg.Text("profile.problem.one_of", map[string]string{"value": value, "choices": strings.Join(choices, ", ")}))
		return false
	}
	return true
}

func (v *validator) account(name string, raw rawAccount) Account {
	path := "account." + name
	v.name(path, name)
	a := Account{Name: name, Agent: Agent(raw.Agent), Plan: raw.Plan, Auth: Auth(raw.Auth), Secret: secret.Ref(raw.Secret), Identity: raw.Identity}
	if v.required(path+".agent", raw.Agent) {
		v.oneOf(path+".agent", raw.Agent, agents)
	}
	if a.Agent == AgentClaude && v.required(path+".plan", raw.Plan) {
		v.oneOf(path+".plan", raw.Plan, claudePlans)
	}
	if v.required(path+".auth", raw.Auth) {
		v.oneOf(path+".auth", raw.Auth, auths)
	}
	switch {
	case a.Auth == AuthAPIKey && raw.Secret == "":
		v.add(path+".secret", msg.Text("profile.problem.secret_need", nil))
	case a.Auth != AuthAPIKey && raw.Secret != "":
		v.add(path+".secret", msg.Text("profile.problem.secret_extra", nil))
	case raw.Secret != "" && !a.Secret.Valid():
		// The value itself is never echoed: it may be the secret.
		v.add(path+".secret", msg.Text("profile.problem.secret_value", nil))
	}
	if a.Auth == AuthWIF && a.Plan != "api" {
		v.add(path+".auth", msg.Text("profile.problem.wif", nil))
	}
	if raw.Identity != "" && !emailRe.MatchString(raw.Identity) {
		v.add(path+".identity", msg.Text("profile.problem.email", map[string]string{"value": raw.Identity}))
	}
	return a
}

func (v *validator) tiers(raw rawTiers, p *Profile) {
	for _, plan := range slices.Sorted(maps.Keys(raw.Claude)) {
		path := "tier.claude." + plan
		if !v.oneOf(path, plan, claudePlans) {
			continue
		}
		p.Tiers.Claude[plan] = v.tierTable(path, raw.Claude[plan], true, func(key, model string) {
			if plan == "pro" && isOpus(model) {
				v.add(path+"."+key, msg.Text("profile.problem.pro_opus", nil))
			}
		})
	}
	if raw.Codex != nil {
		p.Tiers.Codex = v.tierTable("tier.codex", raw.Codex, false, nil)
	}
}

// isOpus reports whether model names an Opus model, which the Pro plan cannot use: the
// aliases opus, opusplan and best (the same model as opus), or a full name with an "opus"
// part, in the current (claude-opus-5-5) or the older (claude-3-opus-20240229) form.
func isOpus(model string) bool {
	model, _, _ = strings.Cut(strings.ToLower(model), "[") // opus[1m]
	switch model {
	case "opus", "opusplan", "best":
		return true
	}
	return strings.HasPrefix(model, "claude-") && slices.Contains(strings.Split(model, "-"), "opus")
}

// tierTable checks one tier table: every tier present, no other key, and model values a
// Claude alias or full name (claude) or a single token (codex).
func (v *validator) tierTable(path string, raw map[string]string, claude bool, extra func(key, model string)) map[Tier]string {
	out := map[Tier]string{}
	for _, t := range tiers {
		if _, ok := raw[t]; !ok {
			v.add(path+"."+t, msg.Text("profile.problem.required", nil))
		}
	}
	for _, key := range slices.Sorted(maps.Keys(raw)) {
		model := raw[key]
		if !slices.Contains(tiers, key) {
			v.add(path+"."+key, msg.Text("profile.problem.unknown_key", nil))
			continue
		}
		valid := modelRe.MatchString(model)
		if claude {
			valid = slices.Contains(tierAliases, model) || claudeRe.MatchString(model)
		}
		if !valid {
			v.add(path+"."+key, msg.Text("profile.problem.model", map[string]string{"value": model}))
			continue
		}
		if extra != nil {
			extra(key, model)
		}
		out[Tier(key)] = model
	}
	return out
}

func (v *validator) workspace(name string, raw rawWorkspace, p *Profile) Workspace {
	path := "workspace." + name
	v.name(path, name)
	w := Workspace{Name: name, Claude: raw.Claude, Codex: raw.Codex, Policy: raw.Policy, Client: raw.Client}
	if v.required(path+".dir", raw.Dir) {
		w.Dir = v.dir(path+".dir", raw.Dir, name, p)
	}
	v.agentKey(path+".claude", raw.Claude, AgentClaude, p)
	v.agentKey(path+".codex", raw.Codex, AgentCodex, p)
	w.Agent = v.agentConfig(path+".agent", raw.Agent)
	if a, ok := p.Accounts[raw.Claude]; ok && a.Agent == AgentClaude && a.Plan == "pro" {
		for key, model := range map[string]string{"model": w.Agent.Model, "advisor": w.Agent.Advisor} {
			if isOpus(model) {
				v.add(path+".agent."+key, msg.Text("profile.problem.pro_opus", nil))
			}
		}
	}
	w.Gate = v.gate(path+".gate", raw.Gate)
	return w
}

// dir expands ~, requires an absolute path and records the canonical form. The directory
// need not exist, as it may sit on an unmounted volume; one that cannot be resolved on this
// machine (a parent without permission, a file in the way) is compared as written, so a
// profile shared between machines does not fail on one of them.
func (v *validator) dir(path, raw, name string, p *Profile) string {
	expanded := xdg.Expand(raw, v.home)
	if !filepath.IsAbs(expanded) {
		v.add(path, msg.Text("profile.problem.dir", map[string]string{"value": raw}))
		return ""
	}
	expanded = filepath.Clean(expanded)
	p.canonical[name] = canonicalDir(expanded)
	return expanded
}

// canonicalDir resolves dir, an absolute path, falling back to dir itself.
func canonicalDir(dir string) string {
	if c, err := xdg.Canonical(dir); err == nil {
		return c
	}
	return filepath.Clean(dir)
}

func (v *validator) agentKey(path, account string, want Agent, p *Profile) {
	if account == "" {
		return // the agent is not allowed in this workspace
	}
	a, ok := p.Accounts[account]
	switch {
	case !ok:
		v.add(path, msg.Text("profile.problem.no_account", map[string]string{"name": account}))
	case a.Agent != want && slices.Contains(agents, string(a.Agent)):
		v.add(path, msg.Text("profile.problem.wrong_agent", map[string]string{"name": account, "agent": string(a.Agent), "want": string(want)}))
	}
}

func (v *validator) agentConfig(path string, raw rawAgent) AgentConfig {
	for i, t := range raw.Toolchains {
		v.oneOf(path+".toolchains["+strconv.Itoa(i)+"]", t, toolchains)
	}
	if raw.Tier != "" {
		v.oneOf(path+".tier", raw.Tier, tiers)
	}
	if raw.Effort != "" {
		v.oneOf(path+".effort", raw.Effort, efforts)
	}
	for key, model := range map[string]string{"model": raw.Model, "advisor": raw.Advisor} {
		if model != "" && !modelRe.MatchString(model) {
			v.add(path+"."+key, msg.Text("profile.problem.model", map[string]string{"value": model}))
		}
	}
	for i, rule := range raw.Allow {
		v.rule(path+".allow["+strconv.Itoa(i)+"]", rule)
	}
	for i, d := range raw.Domains {
		if !domainRe.MatchString(d) {
			v.add(path+".domains["+strconv.Itoa(i)+"]", msg.Text("profile.problem.domain", map[string]string{"value": d}))
		}
	}
	return AgentConfig{
		Toolchains: raw.Toolchains, Tier: Tier(raw.Tier), Model: raw.Model, Effort: raw.Effort,
		Advisor: raw.Advisor, CodeMode: raw.CodeMode, CrossSession: raw.CrossSession,
		Allow: raw.Allow, Domains: raw.Domains,
	}
}

// rule checks a Claude Code permission rule, Tool or Tool(specifier). A rule that matches
// every use of a tool is refused: a bare name (Bash), a specifier made only of wildcards and
// path roots (Bash(*), Read(:*), Read(**), Edit(//**), Read(~/**)) or domain:*, and an MCP
// server alone; only a full MCP tool name (mcp__server__tool) may stand bare.
func (v *validator) rule(path, rule string) {
	m := ruleRe.FindStringSubmatch(rule)
	spec := ""
	if m != nil {
		spec = strings.TrimSpace(m[3])
	}
	if m == nil || m[2] != "" && spec == "" {
		v.add(path, msg.Text("profile.problem.rule", map[string]string{"value": rule}))
		return
	}
	open := strings.Trim(strings.TrimPrefix(spec, "domain:"), "*/~:. ") == ""
	if m[2] == "" {
		parts := strings.Split(m[1], "__")
		open = parts[0] != "mcp" || len(parts) < 3 || slices.Contains(parts[1:], "")
	}
	if open {
		v.add(path, msg.Text("profile.problem.open_rule", map[string]string{"value": rule}))
	}
}

func (v *validator) gate(path string, raw rawGate) Gate {
	g := Gate{Command: raw.Command}
	if raw.Timeout == "" {
		return g
	}
	d, err := time.ParseDuration(raw.Timeout)
	switch {
	case err != nil || d <= 0:
		v.add(path+".timeout", msg.Text("profile.problem.duration", map[string]string{"value": raw.Timeout}))
	case d > maxGateTimeout:
		v.add(path+".timeout", msg.Text("profile.problem.timeout_max", map[string]string{"value": raw.Timeout}))
	default:
		g.Timeout = d
	}
	return g
}

// sameDirs reports workspaces that share a directory; nesting is allowed. Two directories
// are the same when each contains the other, which follows the platform's case rule.
func (v *validator) sameDirs(p *Profile) {
	names := slices.Sorted(maps.Keys(p.canonical))
	for i, name := range names {
		for _, earlier := range names[:i] {
			a, b := p.canonical[earlier], p.canonical[name]
			if xdg.Contains(a, b) && xdg.Contains(b, a) {
				v.add("workspace."+name+".dir", msg.Text("profile.problem.same_dir", map[string]string{"other": earlier}))
				break
			}
		}
	}
}
