package profile

import (
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/hoangthaininh/squadrn-cli/internal/compat"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/secret"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// maxGateTimeout is the timeout squadrn gives the Stop hook in the core plugin's hooks.json
// (its own value, not a Claude Code limit); a gate cannot outlast the hook that runs it.
const maxGateTimeout = 180 * time.Second

var (
	namePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{1,31}$`)
	// policyPattern is where a workspace's policy lives: a Markdown file in policies/, one
	// of the files a profile repository may hold (CheckFiles).
	policyPattern = regexp.MustCompile(`^policies/[^/]+\.md$`)
	emailShape    = regexp.MustCompile(`^[^@\s]+@[^@\s.]+(\.[^@\s.]+)+$`)

	backends = []string{"pass", "keychain", "onepassword", "env"}
	plans    = []string{"pro", "max", "ultra", "team", "enterprise", "api"}
	auths    = []Auth{AuthSubscription, AuthAPIKey, AuthOAuthToken, AuthWIF}
	tiers    = []Tier{TierFast, TierBalanced, TierDeep}
	efforts  = []string{"low", "medium", "high", "xhigh"} // effortLevel refuses max (Model configuration)
)

func (d *decoder) profile(raw map[string]any) *Profile {
	p := &Profile{
		Accounts:   map[string]Account{},
		Workspaces: map[string]Workspace{},
	}
	var newer bool
	p.Schema, newer = d.schema(raw)
	if newer {
		// A newer schema may add keys and rules this binary does not know, so checking the
		// rest against today's rules would only report false problems.
		return p
	}
	d.known(nil, raw, "schema", "defaults", "account", "workspace", "tier")
	if v, ok := raw["defaults"]; ok {
		d.defaults(v, &p.Defaults)
	}
	if v, ok := raw["account"]; ok {
		if m, ok := d.table([]string{"account"}, v); ok {
			for name, v := range m {
				if a, ok := d.account(name, v); ok {
					p.Accounts[name] = a
				}
			}
		}
	}
	if v, ok := raw["tier"]; ok {
		p.Tiers = d.tiers(v)
	}
	if v, ok := raw["workspace"]; ok {
		if m, ok := d.table([]string{"workspace"}, v); ok {
			for name, v := range m {
				if ws, ok := d.workspace(name, v, p.Accounts); ok {
					p.Workspaces[name] = ws
				}
			}
		}
	}
	d.crossChecks(p)
	return p
}

// schema returns the schema number, and true when this binary is too old to read it.
func (d *decoder) schema(raw map[string]any) (int, bool) {
	path := []string{"schema"}
	v, ok := raw["schema"]
	if !ok {
		d.add(path, msg.Text("profile.problem.required", nil))
		return 0, false
	}
	n, ok := v.(int64)
	if !ok {
		d.add(path, msg.Text("profile.problem.not_integer", nil))
		return 0, false
	}
	// This binary reads its own schema and the one before it.
	problem, newer := schemaProblem(n, max(1, MaxSchema-1), MaxSchema)
	if problem != "" {
		d.add(path, problem)
		return 0, newer
	}
	return int(n), false
}

// schemaProblem describes schema n for a binary that reads oldest to newest; it is empty
// when n is readable, and newer is true when n is past newest.
func schemaProblem(n, oldest, newest int64) (problem string, newer bool) {
	schema, lo, hi := strconv.FormatInt(n, 10), strconv.FormatInt(oldest, 10), strconv.FormatInt(newest, 10)
	switch {
	case n > newest:
		return msg.Text("profile.problem.schema_newer", map[string]string{"schema": schema, "max": hi}), true
	case n < oldest && oldest == newest:
		return msg.Text("profile.problem.schema_old_one", map[string]string{"schema": schema, "max": hi}), false
	case n < oldest:
		return msg.Text("profile.problem.schema_old", map[string]string{"schema": schema, "min": lo, "max": hi}), false
	}
	return "", false
}

func (d *decoder) defaults(v any, out *Defaults) {
	path := []string{"defaults"}
	m, ok := d.table(path, v)
	if !ok {
		return
	}
	d.known(path, m, "secret_backend")
	if s, ok := d.str(path, m, "secret_backend"); ok {
		if slices.Contains(backends, s) {
			out.SecretBackend = s
		} else {
			d.add(join(path, "secret_backend"), msg.Text("profile.problem.backend_choice", nil))
		}
	}
}

// account decodes [account.<name>]; ok is false only when it is not a table. An account
// with problems is still returned, so references to it are checked against what is known.
func (d *decoder) account(name string, v any) (Account, bool) {
	path := []string{"account", name}
	if !namePattern.MatchString(name) {
		d.add(path, msg.Text("profile.problem.name", nil))
	}
	m, ok := d.table(path, v)
	if !ok {
		return Account{}, false
	}
	d.known(path, m, "agent", "plan", "auth", "secret", "secret_expires", "identity", "own_setup", "own_mcp")
	a := Account{Name: name}

	if s, ok := d.required(path, m, "agent"); ok {
		if slices.Contains(Agents(), Agent(s)) {
			a.Agent = Agent(s)
		} else {
			d.add(join(path, "agent"), msg.Text("profile.problem.agent_choice", nil))
		}
	}

	var planOK bool
	if a.Agent == AgentClaude {
		// plan is optional: Claude Code does not tell which plan an account is on (ADR 0044).
		if s, ok := d.str(path, m, "plan"); ok {
			if slices.Contains(plans, s) {
				a.Plan, planOK = s, true
			} else {
				d.add(join(path, "plan"), msg.Text("profile.problem.plan_choice", nil))
			}
		}
	} else if s, ok := d.str(path, m, "plan"); ok {
		a.Plan = s
	}

	if s, ok := d.required(path, m, "auth"); ok {
		if slices.Contains(auths, Auth(s)) {
			a.Auth = Auth(s)
		} else {
			d.add(join(path, "auth"), msg.Text("profile.problem.auth_choice", nil))
		}
	}
	if a.Auth == AuthWIF && a.Agent == AgentClaude && (planOK || a.Plan == "") && a.Plan != "api" {
		d.add(join(path, "plan"), msg.Text("profile.problem.wif_plan", nil))
	}

	if a.Auth == AuthOAuthToken {
		if a.Agent != "" && a.Agent != AgentClaude {
			d.add(join(path, "auth"), msg.Text("profile.problem.oauth_agent", nil))
		}
		if a.Agent == AgentClaude && a.Plan == "api" {
			d.add(join(path, "plan"), msg.Text("profile.problem.oauth_plan", nil))
		}
	}

	// The value of secret is never put in a message: it may be a pasted key (INV-6).
	_, hasSecret := m["secret"]
	switch {
	case a.Auth.NeedsSecret():
		if s, ok := d.required(path, m, "secret"); ok {
			switch ref := secret.Ref(s); {
			case !ref.Valid():
				d.add(join(path, "secret"), msg.Text("profile.problem.secret_ref", nil))
			case a.Auth == AuthOAuthToken && !LocalSecret(ref):
				d.add(join(path, "secret"), msg.Text("profile.problem.secret_network", nil))
			default:
				a.Secret = ref
			}
		}
	case hasSecret && a.Auth != "":
		d.add(join(path, "secret"), msg.Text("profile.problem.secret_unused", nil))
	}

	if s, ok := d.str(path, m, "secret_expires"); ok {
		switch {
		case !ValidDay(s):
			d.add(join(path, "secret_expires"), msg.Text("profile.problem.day", nil))
		case a.Auth != "" && a.Auth != AuthOAuthToken:
			d.add(join(path, "secret_expires"), msg.Text("profile.problem.expires_unused", nil))
		default:
			a.SecretExpires = s
		}
	}

	if s, ok := d.str(path, m, "identity"); ok {
		if emailShape.MatchString(s) {
			a.Identity = s
		} else {
			d.add(join(path, "identity"), msg.Text("profile.problem.email", nil))
		}
	}

	a.OwnSetup, a.OwnMcp = d.boolean(path, m, "own_setup"), d.boolean(path, m, "own_mcp")
	for key, set := range map[string]bool{"own_setup": a.OwnSetup, "own_mcp": a.OwnMcp} {
		if set && a.Agent != "" && a.Agent != AgentClaude {
			d.add(join(path, key), msg.Text("profile.problem.claude_only", nil))
		}
	}
	return a, true
}

func (d *decoder) tiers(v any) Tiers {
	var t Tiers
	path := []string{"tier"}
	m, ok := d.table(path, v)
	if !ok {
		return t
	}
	d.known(path, m, "claude", "codex")
	if v, ok := m["claude"]; ok {
		cpath := join(path, "claude")
		if cm, ok := d.table(cpath, v); ok {
			t.Claude = map[string]map[Tier]string{}
			for plan, v := range cm {
				ppath := join(cpath, plan)
				if !slices.Contains(plans, plan) {
					d.add(ppath, msg.Text("profile.problem.plan_choice", nil))
					continue
				}
				if models, ok := d.tierTable(ppath, v, validTierModel, msg.Text("profile.problem.tier_model", nil)); ok {
					t.Claude[plan] = models
				}
			}
		}
	}
	if v, ok := m["codex"]; ok {
		if models, ok := d.tierTable(join(path, "codex"), v, validCodexModel, msg.Text("profile.problem.codex_model", nil)); ok {
			t.Codex = models
		}
	}
	return t
}

// tierTable decodes a table that maps every tier to a model accepted by valid.
func (d *decoder) tierTable(path []string, v any, valid func(string) bool, invalid string) (map[Tier]string, bool) {
	m, ok := d.table(path, v)
	if !ok {
		return nil, false
	}
	d.known(path, m, string(TierFast), string(TierBalanced), string(TierDeep))
	models := map[Tier]string{}
	for _, t := range tiers {
		s, ok := d.required(path, m, string(t))
		if !ok {
			continue
		}
		if !valid(s) {
			d.add(join(path, string(t)), invalid)
			continue
		}
		models[t] = s
	}
	return models, true
}

// workspace decodes [workspace.<name>]; accounts holds every account table, valid or not.
// ok is false only when it is not a table: a workspace with a bad dir is still returned, so
// the checks that span tables still see it and every problem is reported at once.
func (d *decoder) workspace(name string, v any, accounts map[string]Account) (Workspace, bool) {
	path := []string{"workspace", name}
	if !namePattern.MatchString(name) {
		d.add(path, msg.Text("profile.problem.name", nil))
	}
	m, ok := d.table(path, v)
	if !ok {
		return Workspace{}, false
	}
	keys := []string{"dir"}
	for _, a := range Agents() {
		keys = append(keys, string(a))
	}
	d.known(path, m, append(keys, "pick", "policy", "client", "gate", "agent")...)
	ws := Workspace{Name: name}
	if s, ok := d.required(path, m, "dir"); ok {
		dir := xdg.Expand(s, d.home)
		switch {
		case strings.ContainsFunc(s, unicode.IsControl):
			// No directory matches a NUL, and a control character would reach the shim.
			d.add(join(path, "dir"), msg.Text("profile.problem.dir_control", nil))
		case filepath.IsAbs(dir):
			ws.Dir = filepath.Clean(dir)
			ws.canonicalDir = canonicalDir(ws.Dir)
		default:
			d.add(join(path, "dir"), msg.Text("profile.problem.relative_dir", nil))
		}
	}
	for _, a := range Agents() {
		if pool := d.accountRefs(path, m, a, accounts); len(pool) > 0 {
			if ws.Pools == nil {
				ws.Pools = map[Agent][]string{}
			}
			ws.Pools[a] = pool
		}
	}
	if s, ok := d.str(path, m, "pick"); ok {
		_, hasClaude := m[string(AgentClaude)]
		switch {
		case !slices.Contains(picks, s):
			d.add(join(path, "pick"), msg.Text("profile.problem.pick_choice", nil))
		case s == PickLeastUsed && !hasClaude:
			// Only the Claude status line records readings; a Codex pool has none to rank.
			d.add(join(path, "pick"), msg.Text("profile.problem.pick_claude", nil))
		default:
			ws.Pick = s
		}
	}
	if s, ok := d.str(path, m, "policy"); ok {
		switch {
		case !policyPattern.MatchString(s):
			d.add(join(path, "policy"), msg.Text("profile.problem.policy_path", nil))
		case d.files != nil && !d.files[s]:
			d.add(join(path, "policy"), msg.Text("profile.problem.policy_missing", nil))
		}
		ws.Policy = s
	}
	ws.Client, _ = d.str(path, m, "client")
	if v, ok := m["gate"]; ok {
		ws.Gate = d.gate(join(path, "gate"), v)
	}
	if v, ok := m["agent"]; ok {
		ws.Agent = d.agentConfig(join(path, "agent"), v)
	}
	return ws, true
}

// accountRefs decodes the workspace key named after agent: one account name, or a non-empty
// list of them whose first is the default (ADR 0039). Each must be an account of that agent,
// named once.
func (d *decoder) accountRefs(path []string, m map[string]any, agent Agent, accounts map[string]Account) []string {
	key := string(agent)
	v, ok := m[key]
	if !ok {
		return nil
	}
	if name, ok := v.(string); ok {
		d.accountRef(join(path, key), name, agent, accounts)
		return []string{name}
	}
	items, ok := v.([]any)
	if !ok || len(items) == 0 {
		d.add(join(path, key), msg.Text("profile.problem.account_list", nil))
		return nil
	}
	names := make([]string, 0, len(items))
	for i, v := range items {
		at := item(path, key, i)
		name, ok := v.(string)
		switch {
		case !ok:
			d.add(at, msg.Text("profile.problem.not_string", nil))
			continue
		case slices.Contains(names, name):
			d.add(at, msg.Text("profile.problem.duplicate_account", map[string]string{"name": name}))
			continue
		}
		d.accountRef(at, name, agent, accounts)
		names = append(names, name)
	}
	return names
}

// accountRef checks that name, at path, is an account of agent.
func (d *decoder) accountRef(path []string, name string, agent Agent, accounts map[string]Account) {
	a, exists := accounts[name]
	switch {
	case !exists:
		d.add(path, msg.Text("profile.problem.no_account", map[string]string{"name": name}))
	case a.Agent != "" && a.Agent != agent:
		d.add(path, msg.Text("profile.problem.wrong_agent", map[string]string{"name": name, "agent": string(a.Agent)}))
	}
}

func (d *decoder) gate(path []string, v any) Gate {
	g := Gate{Sandbox: true}
	m, ok := d.table(path, v)
	if !ok {
		return g
	}
	d.known(path, m, "command", "timeout", "sandbox")
	if _, ok := m["sandbox"]; ok {
		g.Sandbox = d.boolean(path, m, "sandbox")
	}
	g.Command, _ = d.str(path, m, "command")
	if s, ok := d.str(path, m, "timeout"); ok {
		t, err := time.ParseDuration(s)
		switch {
		case err != nil:
			d.add(join(path, "timeout"), msg.Text("profile.problem.duration", nil))
		case t <= 0 || t > maxGateTimeout:
			d.add(join(path, "timeout"), msg.Text("profile.problem.timeout_range", nil))
		default:
			g.Timeout = t
		}
	}
	return g
}

func (d *decoder) agentConfig(path []string, v any) AgentConfig {
	var c AgentConfig
	m, ok := d.table(path, v)
	if !ok {
		return c
	}
	d.known(path, m, "toolchains", "tier", "model", "effort", "advisor", "code_mode", "cross_session", "trust_repos", "safety", "allow", "domains")
	for i, tc := range d.list(path, m, "toolchains") {
		if _, ok := compat.ToolchainNamed(tc); ok {
			c.Toolchains = append(c.Toolchains, tc)
		} else {
			d.add(item(path, "toolchains", i), msg.Text("profile.problem.toolchain", map[string]string{"name": tc}))
		}
	}
	if s, ok := d.str(path, m, "tier"); ok {
		if slices.Contains(tiers, Tier(s)) {
			c.Tier = Tier(s)
		} else {
			d.add(join(path, "tier"), msg.Text("profile.problem.tier_choice", nil))
		}
	}
	if s, ok := d.str(path, m, "model"); ok {
		if validSessionModel(s) {
			c.Model = s
		} else {
			d.add(join(path, "model"), msg.Text("profile.problem.claude_model", nil))
		}
	}
	if s, ok := d.str(path, m, "advisor"); ok {
		if validAdvisorModel(s) {
			c.Advisor = s
		} else {
			d.add(join(path, "advisor"), msg.Text("profile.problem.advisor_model", nil))
		}
	}
	if s, ok := d.str(path, m, "effort"); ok {
		if slices.Contains(efforts, s) {
			c.Effort = s
		} else {
			d.add(join(path, "effort"), msg.Text("profile.problem.effort_choice", nil))
		}
	}
	c.CodeMode = d.boolean(path, m, "code_mode")
	c.CrossSession = d.boolean(path, m, "cross_session")
	c.TrustRepos = d.boolean(path, m, "trust_repos")
	if s, ok := d.str(path, m, "safety"); ok {
		if slices.Contains(safeties, Safety(s)) {
			c.Safety = Safety(s)
		} else {
			d.add(join(path, "safety"), msg.Text("profile.problem.safety_choice", nil))
		}
	}
	for i, rule := range d.list(path, m, "allow") {
		switch checkRule(rule) {
		case ruleInvalid:
			d.add(item(path, "allow", i), msg.Text("profile.problem.rule", map[string]string{"rule": rule}))
		case ruleOpen:
			d.add(item(path, "allow", i), msg.Text("profile.problem.open_rule", map[string]string{"rule": rule}))
		case ruleField:
			d.add(item(path, "allow", i), msg.Text("profile.problem.field_rule", map[string]string{"rule": rule}))
		case ruleAnchored:
			d.add(item(path, "allow", i), msg.Text("profile.problem.anchored_rule", map[string]string{"rule": rule}))
		default:
			c.Allow = append(c.Allow, rule)
		}
	}
	for i, domain := range d.list(path, m, "domains") {
		if validDomain(domain) {
			c.Domains = append(c.Domains, domain)
		} else {
			d.add(item(path, "domains", i), msg.Text("profile.problem.domain", map[string]string{"domain": domain}))
		}
	}
	return c
}

// crossChecks applies the rules that span tables: tiers for every Claude plan in use, the
// Codex tier table of a workspace that picks a Codex model by tier, and directories shared
// by two workspaces.
func (d *decoder) crossChecks(p *Profile) {
	for name, a := range p.Accounts {
		if a.Agent != AgentClaude || !slices.Contains(plans, a.Plan) {
			continue
		}
		if _, ok := p.Tiers.Claude[a.Plan]; !ok {
			d.add([]string{"account", name, "plan"}, msg.Text("profile.problem.no_tier", map[string]string{"plan": a.Plan}))
		}
	}

	names := make([]string, 0, len(p.Workspaces))
	for name := range p.Workspaces {
		names = append(names, name)
	}
	sort.Strings(names)
	for i, name := range names {
		ws := p.Workspaces[name]
		if ws.Default(AgentCodex) != "" && ws.Agent.Tier != "" && p.Tiers.Codex == nil {
			d.add([]string{"workspace", name, "agent", "tier"}, msg.Text("profile.problem.no_codex_tier", nil))
		}
		for _, other := range names[:i] {
			if ws.canonicalDir == "" || p.Workspaces[other].canonicalDir == "" {
				continue // a missing or bad dir, already reported
			}
			if sameDir(p.Workspaces[other].canonicalDir, ws.canonicalDir) {
				d.add([]string{"workspace", name, "dir"}, msg.Text("profile.problem.same_dir", map[string]string{"name": other}))
				break
			}
		}
	}
}

// sameDir compares two canonical directories the way workspace resolution does.
func sameDir(a, b string) bool {
	return xdg.Contains(a, b) && xdg.Contains(b, a)
}

// canonicalDir resolves symlinks in dir. A directory this machine cannot resolve, behind a
// parent without permission or a file in the way, is compared as written instead of failing
// the load: one profile is shared by several machines.
func canonicalDir(dir string) string {
	if c, err := xdg.Canonical(dir); err == nil {
		return c
	}
	return filepath.Clean(dir)
}

var (
	fullModelName = regexp.MustCompile(`^claude-[a-z0-9]+([.-][a-z0-9]+)*$`)
	codexModel    = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)
)

const longContext = "[1m]"

// claudeModels are the Claude Code model aliases from compat/agents.toml.
func claudeModels() compat.Models {
	a, _ := compat.For(string(AgentClaude))
	return a.Models
}

// validTierModel accepts what a subagent's model field takes, since tier values also pick
// subagent models: a tier alias or a full model name (Subagents, frontmatter).
func validTierModel(s string) bool {
	return slices.Contains(claudeModels().Tier, s) || fullModelName.MatchString(s)
}

// validSessionModel accepts what the model setting takes (Model configuration, alias
// table): the tier aliases, the session-only aliases, and [1m] after a long-context alias
// or a full model name.
func validSessionModel(s string) bool {
	if base, ok := strings.CutSuffix(s, longContext); ok {
		return slices.Contains(claudeModels().LongContext, base) || fullModelName.MatchString(base)
	}
	return validTierModel(s) || slices.Contains(claudeModels().Session, s)
}

// validAdvisorModel accepts what advisorModel takes: an advisor alias or a full model name
// (Settings reference, advisorModel).
func validAdvisorModel(s string) bool {
	return slices.Contains(claudeModels().Advisor, s) || fullModelName.MatchString(s)
}

func validCodexModel(s string) bool { return codexModel.MatchString(s) }

// ValidPlan reports whether plan is a plan a Claude account may have.
func ValidPlan(plan string) bool {
	return slices.Contains(plans, plan)
}

// LocalSecret reports whether the backend of r answers on this machine. The program of
// 1Password may go to the network, which nothing the shim or the launcher runs may do (INV-9).
func LocalSecret(r secret.Ref) bool { return r.Backend() != secret.BackendOnePassword }

// ValidDay reports whether s is a day written as YYYY-MM-DD.
func ValidDay(s string) bool {
	_, err := time.Parse(time.DateOnly, s)
	return err == nil
}

// ValidEmail reports whether s may be the identity of an account.
func ValidEmail(s string) bool { return emailShape.MatchString(s) }

// ValidName reports whether name may name an account or a workspace.
func ValidName(name string) bool {
	return namePattern.MatchString(name)
}

// Plans lists the plans a Claude account may have, for completion.
func Plans() []string { return slices.Clone(plans) }

// AuthNames lists the auth values an account may have, for completion.
func AuthNames() []string {
	out := make([]string, len(auths))
	for i, a := range auths {
		out[i] = string(a)
	}
	return out
}
