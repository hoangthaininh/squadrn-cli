package profile

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

func with(snippets ...string) string {
	return base + "\n" + strings.Join(snippets, "\n")
}

func replaced(old, replacement string) string {
	if !strings.Contains(base, old) {
		panic("base has no " + old)
	}
	return strings.Replace(base, old, replacement, 1)
}

func problem(path, key string, args map[string]string) Problem {
	return Problem{Path: path, Message: msg.Text(key, args)}
}

// lineOf returns the 1-based line of the first occurrence of s in doc.
func lineOf(doc, s string) string {
	i := strings.Index(doc, s)
	return strconv.Itoa(strings.Count(doc[:i], "\n") + 1)
}

const codexTiers = `[tier.codex]
fast     = "gpt-6-luna"
balanced = "gpt-6.2-sol"
deep     = "gpt-6.2-sol"
`

const spareClaude = `[account.spare-claude]
agent = "claude"
plan  = "team"
auth  = "subscription"
`

const codexAccount = `[account.x-codex]
agent = "codex"
auth  = "subscription"
`

const proProfile = `
[account.me-claude]
agent = "claude"
plan  = "pro"
auth  = "subscription"

[workspace.me]
dir    = "~/me"
claude = "me-claude"

[tier.claude.pro]
fast     = "haiku"
balanced = "sonnet"
deep     = "sonnet"
`

type ruleCase struct {
	rule string
	name string
	doc  string
	want []Problem // empty: the profile is accepted
}

func ruleCases() []ruleCase {
	unknownEmail := with(codexAccount + `email = "a@b.co"`)
	return []ruleCase{
		{"account.table", "tables", base, nil},
		{"account.keys", "known keys", base, nil},
		{"workspace.table", "tables", base, nil},
		{"gate.table", "table", with("[workspace.acme.gate]\ncommand = \"make check\""), nil},
		{"agent.table", "table", with("[workspace.acme.agent]\ntier = \"fast\"", codexTiers), nil},
		{"tier.table", "tables", base, nil},
		{"schema", "current schema", base, nil},
		{"schema", "missing", replaced("schema = 1\n", ""), []Problem{problem("schema", "profile.problem.required", nil)}},
		{"schema", "newer", replaced("schema = 1", "schema = 2"), []Problem{problem("schema", "profile.problem.schema_newer", map[string]string{"schema": "2", "max": "1"})}},
		{"schema", "newer hides every other problem", strings.Replace(with("[workspace.Bad]\ndir = \"rel\"\nnew_key = 1"), "schema = 1", "schema = 2", 1), []Problem{problem("schema", "profile.problem.schema_newer", map[string]string{"schema": "2", "max": "1"})}},
		{"schema", "older", replaced("schema = 1", "schema = 0"), []Problem{problem("schema", "profile.problem.schema_old_one", map[string]string{"schema": "0", "max": "1"})}},
		{"schema", "not a whole number", replaced("schema = 1", "schema = 1.5"), []Problem{problem("schema", "profile.problem.not_integer", nil)}},

		{"defaults.secret_backend", "pass", with("[defaults]\nsecret_backend = \"pass\""), nil},
		{"defaults.secret_backend", "keychain", with("[defaults]\nsecret_backend = \"keychain\""), nil},
		{"defaults.secret_backend", "onepassword", with("[defaults]\nsecret_backend = \"onepassword\""), nil},
		{"defaults.secret_backend", "env", with("[defaults]\nsecret_backend = \"env\""), nil},
		{"defaults.secret_backend", "unknown backend", with("[defaults]\nsecret_backend = \"vault\""), []Problem{problem("defaults.secret_backend", "profile.problem.backend_choice", nil)}},
		{"defaults.secret_backend", "defaults not a table", replaced("schema = 1", "schema = 1\ndefaults = \"pass\""), []Problem{problem("defaults", "profile.problem.not_table", nil)}},

		{"account.name", "pattern", with(strings.Replace(codexAccount, "x-codex", "a1-b2", 1)), nil},
		{"account.name", "uppercase", with(strings.Replace(codexAccount, "x-codex", "Acme", 1)), []Problem{problem("account.Acme", "profile.problem.name", nil)}},
		{"account.name", "one letter", with(strings.Replace(codexAccount, "x-codex", "a", 1)), []Problem{problem("account.a", "profile.problem.name", nil)}},
		{"account.name", "leading digit", with(strings.Replace(codexAccount, "x-codex", "1acme", 1)), []Problem{problem("account.1acme", "profile.problem.name", nil)}},
		{"account.name", "underscore", with(strings.Replace(codexAccount, "x-codex", "a_b", 1)), []Problem{problem("account.a_b", "profile.problem.name", nil)}},
		{"account.name", "33 characters", with(strings.Replace(codexAccount, "x-codex", "a"+strings.Repeat("b", 32), 1)), []Problem{problem("account.a"+strings.Repeat("b", 32), "profile.problem.name", nil)}},
		{"account.table", "not a table", with("[account]\nx-codex = 1"), []Problem{problem("account.x-codex", "profile.problem.not_table", nil)}},
		{"account.keys", "unknown key", unknownEmail, []Problem{problem("account.x-codex.email", "profile.problem.unknown_key", map[string]string{"line": lineOf(unknownEmail, "email")})}},

		{"account.agent", "codex", with(codexAccount), nil},
		{"account.agent", "missing", with("[account.x-codex]\nauth = \"subscription\""), []Problem{problem("account.x-codex.agent", "profile.problem.required", nil)}},
		{"account.agent", "unknown agent", with(strings.Replace(codexAccount, `"codex"`, `"gemini"`, 1)), []Problem{problem("account.x-codex.agent", "profile.problem.agent_choice", nil)}},

		{"account.plan", "ultra", with("[account.u-claude]\nagent = \"claude\"\nplan = \"ultra\"\nauth = \"subscription\"", "[tier.claude.ultra]\nfast = \"haiku\"\nbalanced = \"sonnet\"\ndeep = \"fable\""), nil},
		{"account.plan", "codex plan is free", with(codexAccount + `plan = "plus"`), nil},
		{"account.plan", "claude without plan", with("[account.x-claude]\nagent = \"claude\"\nauth = \"subscription\""), nil},
		{"account.plan", "claude unknown plan", with("[account.x-claude]\nagent = \"claude\"\nplan = \"gold\"\nauth = \"subscription\""), []Problem{problem("account.x-claude.plan", "profile.problem.plan_choice", nil)}},

		{"account.auth", "subscription", base, nil},
		{"account.auth", "missing", with("[account.x-codex]\nagent = \"codex\""), []Problem{problem("account.x-codex.auth", "profile.problem.required", nil)}},
		{"account.auth", "unknown method", with(strings.Replace(codexAccount, `"subscription"`, `"oauth"`, 1)), []Problem{problem("account.x-codex.auth", "profile.problem.auth_choice", nil)}},

		{"account.secret", "api-key with a reference", with("[account.x-codex]\nagent = \"codex\"\nauth = \"api-key\"\nsecret = \"op://vault/openai/key\""), nil},
		{"account.secret", "api-key without secret", with("[account.x-codex]\nagent = \"codex\"\nauth = \"api-key\""), []Problem{problem("account.x-codex.secret", "profile.problem.required", nil)}},
		{"account.secret", "api-key with a value", with("[account.x-codex]\nagent = \"codex\"\nauth = \"api-key\"\nsecret = \"sk-123\""), []Problem{problem("account.x-codex.secret", "profile.problem.secret_ref", nil)}},
		{"account.secret", "keychain without an account part", with("[account.x-codex]\nagent = \"codex\"\nauth = \"api-key\"\nsecret = \"keychain:squadrn\""), []Problem{problem("account.x-codex.secret", "profile.problem.secret_ref", nil)}},
		{"account.secret", "pass path read as a flag", with("[account.x-codex]\nagent = \"codex\"\nauth = \"api-key\"\nsecret = \"pass:-c\""), []Problem{problem("account.x-codex.secret", "profile.problem.secret_ref", nil)}},
		{"account.secret", "1Password names with spaces", with("[account.x-codex]\nagent = \"codex\"\nauth = \"api-key\"\nsecret = \"op://Dev/OpenAI CI/credential\""), nil},
		{"account.secret", "subscription with secret", with(codexAccount + `secret = "pass:x"`), []Problem{problem("account.x-codex.secret", "profile.problem.secret_unused", nil)}},
		{"account.secret", "wif with secret", with("[account.x-codex]\nagent = \"codex\"\nauth = \"wif\"\nsecret = \"pass:x\""), []Problem{problem("account.x-codex.secret", "profile.problem.secret_unused", nil)}},

		{"account.oauth", "without a plan", with("[account.tok]\nagent = \"claude\"\nauth = \"oauth-token\"\nsecret = \"pass:x\""), nil},
		{"account.oauth", "with its last day", with("[account.tok]\nagent = \"claude\"\nauth = \"oauth-token\"\nsecret = \"env:TOK\"\nsecret_expires = \"2027-12-31\""), nil},
		{"account.oauth", "without a secret", with("[account.tok]\nagent = \"claude\"\nauth = \"oauth-token\""), []Problem{problem("account.tok.secret", "profile.problem.required", nil)}},
		{"account.oauth", "a pasted token", with("[account.tok]\nagent = \"claude\"\nauth = \"oauth-token\"\nsecret = \"sk-ant-oat01-x\""), []Problem{problem("account.tok.secret", "profile.problem.secret_ref", nil)}},
		{"account.oauth", "1Password", with("[account.tok]\nagent = \"claude\"\nauth = \"oauth-token\"\nsecret = \"op://v/i/f\""), []Problem{problem("account.tok.secret", "profile.problem.secret_network", nil)}},
		{"account.oauth", "codex", with("[account.tok]\nagent = \"codex\"\nauth = \"oauth-token\"\nsecret = \"pass:x\""), []Problem{problem("account.tok.auth", "profile.problem.oauth_agent", nil)}},
		{"account.oauth", "plan api", with("[account.tok]\nagent = \"claude\"\nplan = \"api\"\nauth = \"oauth-token\"\nsecret = \"pass:x\"", "[tier.claude.api]\nfast = \"haiku\"\nbalanced = \"sonnet\"\ndeep = \"opus\""), []Problem{problem("account.tok.plan", "profile.problem.oauth_plan", nil)}},
		{"account.oauth", "not a day", with("[account.tok]\nagent = \"claude\"\nauth = \"oauth-token\"\nsecret = \"pass:x\"\nsecret_expires = \"2027-02-30\""), []Problem{problem("account.tok.secret_expires", "profile.problem.day", nil)}},
		{"account.oauth", "a day with another auth", with("[account.tok]\nagent = \"claude\"\nauth = \"subscription\"\nsecret_expires = \"2027-12-31\""), []Problem{problem("account.tok.secret_expires", "profile.problem.expires_unused", nil)}},
		{"account.wif", "claude on api", with("[account.ci-claude]\nagent = \"claude\"\nplan = \"api\"\nauth = \"wif\"", "[tier.claude.api]\nfast = \"haiku\"\nbalanced = \"sonnet\"\ndeep = \"opus\""), nil},
		{"account.wif", "codex without plan", with("[account.ci-codex]\nagent = \"codex\"\nauth = \"wif\""), nil},
		{"account.wif", "codex with any plan", with("[account.ci-codex]\nagent = \"codex\"\nplan = \"business\"\nauth = \"wif\""), nil},
		{"account.wif", "claude on team", with("[account.ci-claude]\nagent = \"claude\"\nplan = \"team\"\nauth = \"wif\""), []Problem{problem("account.ci-claude.plan", "profile.problem.wif_plan", nil)}},
		{"account.wif", "claude without plan", with("[account.ci-claude]\nagent = \"claude\"\nauth = \"wif\""), []Problem{problem("account.ci-claude.plan", "profile.problem.wif_plan", nil)}},

		{"account.identity", "email", with(codexAccount + `identity = "dev@acme.com"`), nil},
		{"account.identity", "no domain", with(codexAccount + `identity = "dev"`), []Problem{problem("account.x-codex.identity", "profile.problem.email", nil)}},
		{"account.identity", "no dot", with(codexAccount + `identity = "dev@acme"`), []Problem{problem("account.x-codex.identity", "profile.problem.email", nil)}},
		{"account.identity", "space", with(codexAccount + `identity = "d v@acme.com"`), []Problem{problem("account.x-codex.identity", "profile.problem.email", nil)}},
		{"account.own", "claude", with("[account.mine]\nagent = \"claude\"\nauth = \"subscription\"\nown_setup = true\nown_mcp = true"), nil},
		{"account.own", "false on codex", with(codexAccount + "own_setup = false"), nil},
		{"account.own", "setup on codex", with(codexAccount + "own_setup = true"), []Problem{problem("account.x-codex.own_setup", "profile.problem.claude_only", nil)}},
		{"account.own", "mcp on codex", with(codexAccount + "own_mcp = true"), []Problem{problem("account.x-codex.own_mcp", "profile.problem.claude_only", nil)}},
		{"account.own", "string instead of bool", with("[account.mine]\nagent = \"claude\"\nauth = \"subscription\"\nown_setup = \"yes\""), []Problem{problem("account.mine.own_setup", "profile.problem.not_bool", nil)}},

		{"account.tier", "plan with its tier table", base, nil},
		{"account.tier", "plan without tier table", with("[account.me-claude]\nagent = \"claude\"\nplan = \"max\"\nauth = \"subscription\""), []Problem{problem("account.me-claude.plan", "profile.problem.no_tier", map[string]string{"plan": "max"})}},

		{"workspace.name", "pattern", with("[workspace.globex-2]\ndir = \"~/globex\""), nil},
		{"workspace.name", "uppercase", with("[workspace.Globex]\ndir = \"~/globex\""), []Problem{problem("workspace.Globex", "profile.problem.name", nil)}},
		{"workspace.table", "not a table", with("[workspace]\nglobex = \"~/globex\""), []Problem{problem("workspace.globex", "profile.problem.not_table", nil)}},

		{"workspace.dir", "absolute", with("[workspace.globex]\ndir = \"/srv/globex\""), nil},
		{"workspace.dir", "home itself", with("[workspace.globex]\ndir = \"~\""), nil},
		{"workspace.dir", "missing", with("[workspace.globex]\nclaude = \"acme-claude\""), []Problem{problem("workspace.globex.dir", "profile.problem.required", nil)}},
		{"workspace.dir", "relative", with("[workspace.globex]\ndir = \"code/globex\""), []Problem{problem("workspace.globex.dir", "profile.problem.relative_dir", nil)}},
		{"workspace.dir", "control character", with("[workspace.globex]\ndir = \"~/glo\\u0000bex\""), []Problem{problem("workspace.globex.dir", "profile.problem.dir_control", nil)}},
		{"workspace.dir", "another user's home", with("[workspace.globex]\ndir = \"~bob/globex\""), []Problem{problem("workspace.globex.dir", "profile.problem.relative_dir", nil)}},

		{"workspace.same_dir", "nested", with("[workspace.api]\ndir = \"~/work/acme/api\""), nil},
		{"workspace.same_dir", "sibling with a common prefix", with("[workspace.acme-old]\ndir = \"~/work/acme-old\""), nil},
		{"workspace.same_dir", "two bad dirs are not the same directory", with("[workspace.w1]\ndir = \"~/\\u0007\"\n[workspace.w2]\ndir = \"~/\\u0007\""), []Problem{
			problem("workspace.w1.dir", "profile.problem.dir_control", nil),
			problem("workspace.w2.dir", "profile.problem.dir_control", nil),
		}},
		{"workspace.same_dir", "same directory", with("[workspace.zz]\ndir = \"~/work/acme/\""), []Problem{problem("workspace.zz.dir", "profile.problem.same_dir", map[string]string{"name": "acme"})}},

		{"workspace.accounts", "no agent at all", with("[workspace.globex]\ndir = \"~/globex\""), nil},
		{"workspace.accounts", "missing account", with("[workspace.globex]\ndir = \"~/globex\"\nclaude = \"globex-claude\""), []Problem{problem("workspace.globex.claude", "profile.problem.no_account", map[string]string{"name": "globex-claude"})}},
		{"workspace.accounts", "claude key names a codex account", with("[workspace.globex]\ndir = \"~/globex\"\nclaude = \"acme-codex\""), []Problem{problem("workspace.globex.claude", "profile.problem.wrong_agent", map[string]string{"name": "acme-codex", "agent": "codex"})}},
		{"workspace.accounts", "codex key names a claude account", with("[workspace.globex]\ndir = \"~/globex\"\ncodex = \"acme-claude\""), []Problem{problem("workspace.globex.codex", "profile.problem.wrong_agent", map[string]string{"name": "acme-claude", "agent": "claude"})}},

		{"workspace.pool", "list of accounts", with(spareClaude, "[workspace.globex]\ndir = \"~/globex\"\nclaude = [\"acme-claude\", \"spare-claude\"]"), nil},
		{"workspace.pool", "list of one", with("[workspace.globex]\ndir = \"~/globex\"\ncodex = [\"acme-codex\"]"), nil},
		{"workspace.pool", "empty list", with("[workspace.globex]\ndir = \"~/globex\"\nclaude = []"), []Problem{problem("workspace.globex.claude", "profile.problem.account_list", nil)}},
		{"workspace.pool", "neither name nor list", with("[workspace.globex]\ndir = \"~/globex\"\nclaude = 1"), []Problem{problem("workspace.globex.claude", "profile.problem.account_list", nil)}},
		{"workspace.pool", "element not a string", with("[workspace.globex]\ndir = \"~/globex\"\nclaude = [\"acme-claude\", 1]"), []Problem{problem("workspace.globex.claude[1]", "profile.problem.not_string", nil)}},
		{"workspace.pool", "duplicate", with("[workspace.globex]\ndir = \"~/globex\"\nclaude = [\"acme-claude\", \"acme-claude\"]"), []Problem{problem("workspace.globex.claude[1]", "profile.problem.duplicate_account", map[string]string{"name": "acme-claude"})}},
		{"workspace.pool", "missing account in the list", with("[workspace.globex]\ndir = \"~/globex\"\nclaude = [\"acme-claude\", \"nobody\"]"), []Problem{problem("workspace.globex.claude[1]", "profile.problem.no_account", map[string]string{"name": "nobody"})}},
		{"workspace.pool", "wrong agent in the list", with("[workspace.globex]\ndir = \"~/globex\"\ncodex = [\"acme-codex\", \"acme-claude\"]"), []Problem{problem("workspace.globex.codex[1]", "profile.problem.wrong_agent", map[string]string{"name": "acme-claude", "agent": "claude"})}},

		{"workspace.pick", "least-used", with(spareClaude, "[workspace.globex]\ndir = \"~/globex\"\nclaude = [\"acme-claude\", \"spare-claude\"]\npick = \"least-used\""), nil},
		{"workspace.pick", "manual", with("[workspace.globex]\ndir = \"~/globex\"\nclaude = \"acme-claude\"\npick = \"manual\""), nil},
		{"workspace.pick", "unknown value", with("[workspace.globex]\ndir = \"~/globex\"\nclaude = \"acme-claude\"\npick = \"random\""), []Problem{problem("workspace.globex.pick", "profile.problem.pick_choice", nil)}},
		{"workspace.pick", "not a string", with("[workspace.globex]\ndir = \"~/globex\"\nclaude = \"acme-claude\"\npick = true"), []Problem{problem("workspace.globex.pick", "profile.problem.not_string", nil)}},
		{"workspace.pick", "codex only", with("[workspace.globex]\ndir = \"~/globex\"\ncodex = \"acme-codex\"\npick = \"least-used\""), []Problem{problem("workspace.globex.pick", "profile.problem.pick_claude", nil)}},
		{"workspace.pick", "manual on codex only", with("[workspace.globex]\ndir = \"~/globex\"\ncodex = \"acme-codex\"\npick = \"manual\""), nil},

		{"workspace.text", "policy and client", with("[workspace.globex]\ndir = \"~/globex\"\npolicy = \"policies/globex.md\"\nclient = \"Globex Corp.\""), nil},
		{"workspace.policy", "a Markdown file in policies/", with("[workspace.globex]\ndir = \"~/globex\"\npolicy = \"policies/globex terms.md\""), nil},
		{"workspace.policy", "outside policies/", with("[workspace.globex]\ndir = \"~/globex\"\npolicy = \"globex.md\""), []Problem{problem("workspace.globex.policy", "profile.problem.policy_path", nil)}},
		{"workspace.policy", "not Markdown", with("[workspace.globex]\ndir = \"~/globex\"\npolicy = \"policies/globex.txt\""), []Problem{problem("workspace.globex.policy", "profile.problem.policy_path", nil)}},
		{"workspace.policy", "in a subfolder", with("[workspace.globex]\ndir = \"~/globex\"\npolicy = \"policies/a/globex.md\""), []Problem{problem("workspace.globex.policy", "profile.problem.policy_path", nil)}},
		{"workspace.policy", "only the extension", with("[workspace.globex]\ndir = \"~/globex\"\npolicy = \"policies/.md\""), []Problem{problem("workspace.globex.policy", "profile.problem.policy_path", nil)}},
		{"workspace.text", "client not a string", with("[workspace.globex]\ndir = \"~/globex\"\nclient = 1"), []Problem{problem("workspace.globex.client", "profile.problem.not_string", nil)}},

		{"gate.timeout", "90 seconds", with("[workspace.acme.gate]\ncommand = \"make check\"\ntimeout = \"90s\""), nil},
		{"gate.timeout", "the 180 second limit", with("[workspace.acme.gate]\ntimeout = \"3m\""), nil},
		{"gate.timeout", "over the limit", with("[workspace.acme.gate]\ntimeout = \"181s\""), []Problem{problem("workspace.acme.gate.timeout", "profile.problem.timeout_range", nil)}},
		{"gate.timeout", "zero", with("[workspace.acme.gate]\ntimeout = \"0s\""), []Problem{problem("workspace.acme.gate.timeout", "profile.problem.timeout_range", nil)}},
		{"gate.timeout", "not a duration", with("[workspace.acme.gate]\ntimeout = \"soon\""), []Problem{problem("workspace.acme.gate.timeout", "profile.problem.duration", nil)}},
		{"gate.table", "not a table", replaced("codex  = \"acme-codex\"\n", "codex  = \"acme-codex\"\ngate   = \"make\"\n"), []Problem{problem("workspace.acme.gate", "profile.problem.not_table", nil)}},

		{"agent.toolchains", "all six", with("[workspace.acme.agent]\ntoolchains = [\"pnpm\", \"npm\", \"yarn\", \"bun\", \"go\", \"uv\"]"), nil},
		{"agent.toolchains", "unknown toolchain", with("[workspace.acme.agent]\ntoolchains = [\"go\", \"maven\"]"), []Problem{problem("workspace.acme.agent.toolchains[1]", "profile.problem.toolchain", map[string]string{"name": "maven"})}},
		{"agent.tier", "deep", with("[workspace.acme.agent]\ntier = \"deep\"", codexTiers), nil},
		{"agent.tier", "codex without [tier.codex]", with("[workspace.acme.agent]\ntier = \"deep\""), []Problem{problem("workspace.acme.agent.tier", "profile.problem.no_codex_tier", nil)}},
		{"agent.tier", "claude only, no [tier.codex] needed", replaced("codex  = \"acme-codex\"\n", "") + "\n[workspace.acme.agent]\ntier = \"deep\"", nil},
		{"agent.tier", "a model does not stand in for [tier.codex]", with("[workspace.acme.agent]\ntier = \"deep\"\nmodel = \"opus\""), []Problem{problem("workspace.acme.agent.tier", "profile.problem.no_codex_tier", nil)}},
		{"agent.tier", "unknown tier", with("[workspace.acme.agent]\ntier = \"turbo\""), []Problem{problem("workspace.acme.agent.tier", "profile.problem.tier_choice", nil)}},
		{"agent.effort", "xhigh", with("[workspace.acme.agent]\neffort = \"xhigh\""), nil},
		{"agent.effort", "max, which effortLevel refuses", with("[workspace.acme.agent]\neffort = \"max\""), []Problem{problem("workspace.acme.agent.effort", "profile.problem.effort_choice", nil)}},
		{"agent.effort", "unknown level", with("[workspace.acme.agent]\neffort = \"extreme\""), []Problem{problem("workspace.acme.agent.effort", "profile.problem.effort_choice", nil)}},
		{"agent.safety", "full", with("[workspace.acme.agent]\nsafety = \"full\""), nil},
		{"agent.safety", "basic", with("[workspace.acme.agent]\nsafety = \"basic\""), nil},
		{"agent.safety", "off", with("[workspace.acme.agent]\nsafety = \"off\""), nil},
		{"agent.safety", "unknown level", with("[workspace.acme.agent]\nsafety = \"none\""), []Problem{problem("workspace.acme.agent.safety", "profile.problem.safety_choice", nil)}},
		{"agent.safety", "empty", with("[workspace.acme.agent]\nsafety = \"\""), []Problem{problem("workspace.acme.agent.safety", "profile.problem.safety_choice", nil)}},
		{"agent.bool", "code_mode and cross_session", with("[workspace.acme.agent]\ncode_mode = true\ncross_session = false"), nil},
		{"agent.bool", "string instead of bool", with("[workspace.acme.agent]\ncross_session = \"yes\""), []Problem{problem("workspace.acme.agent.cross_session", "profile.problem.not_bool", nil)}},
		{"agent.table", "not a table", replaced("codex  = \"acme-codex\"\n", "codex  = \"acme-codex\"\nagent  = \"claude\"\n"), []Problem{problem("workspace.acme.agent", "profile.problem.not_table", nil)}},
	}
}

func modelCases() []ruleCase {
	var cases []ruleCase
	for _, m := range []string{"opusplan", "opusplan[1m]", "sonnet[1m]", "opus", "fable", "best", "haiku", "claude-sonnet-5", "claude-opus-4-1", "claude-sonnet-4-5-20250929", "default"} {
		cases = append(cases, ruleCase{"agent.model", m, with("[workspace.acme.agent]\nmodel = \"" + m + "\""), nil})
	}
	for _, m := range []string{"gpt-5", "Sonnet", "claude-", "sonnet ", "sonnet[2m]", "haiku[1m]", "best[1m]", "fable[1m]"} {
		cases = append(cases, ruleCase{"agent.model", m, with("[workspace.acme.agent]\nmodel = \"" + m + "\""),
			[]Problem{problem("workspace.acme.agent.model", "profile.problem.claude_model", nil)}})
	}
	cases = append(cases,
		ruleCase{"agent.model", "opusplan on a pro workspace", base + proProfile + "\n[workspace.me.agent]\nmodel = \"opusplan\"", nil},
		ruleCase{"agent.advisor", "opus", with("[workspace.acme.agent]\nadvisor = \"opus\""), nil},
	)
	// advisorModel takes fable, opus, sonnet or a full name (Settings reference, advisorModel).
	for _, m := range []string{"sonnet", "fable", "claude-opus-5-5"} {
		cases = append(cases, ruleCase{"agent.advisor", m, with("[workspace.acme.agent]\nadvisor = \"" + m + "\""), nil})
	}
	for _, m := range []string{"default", "o3", "haiku", "best", "opusplan", "opus[1m]"} {
		cases = append(cases, ruleCase{"agent.advisor", m, with("[workspace.acme.agent]\nadvisor = \"" + m + "\""),
			[]Problem{problem("workspace.acme.agent.advisor", "profile.problem.advisor_model", nil)}})
	}
	return cases
}

func allowCases() []ruleCase {
	var cases []ruleCase
	for _, rule := range []string{
		"Bash(pnpm db:status *)", "Bash(npm run test:*)", "Read(./src/**)", "Edit(//srv/app/**)",
		"WebFetch(domain:example.com)", "WebFetch(domain:*.example.com)", "Bash(* --version)",
		"mcp__github__get_issue", "mcp__github__get_*", "mcp__plugin_my-plugin_db__query", "Agent(Explore)",
		"Read(~/notes/**)", "Cd(//srv/app/**)", "Bash(path:x)", "Glob(./src/**)",
	} {
		cases = append(cases, ruleCase{"agent.allow", rule, with("[workspace.acme.agent]\nallow = ['" + rule + "']"), nil})
	}
	for _, rule := range []string{
		"Bash", "WebFetch", "Bash(*)", "Bash(:*)", "Bash(* *)", "Read(**)", "Read(//**)", "Edit(~/**)",
		"Read(/**)", "Edit(./**)", "WebFetch(domain:*)", "mcp__github", "mcp__github__*", "mcp__github__", "mcp____tool",
	} {
		cases = append(cases, ruleCase{"agent.allow", "open " + rule, with("[workspace.acme.agent]\nallow = ['" + rule + "']"),
			[]Problem{problem("workspace.acme.agent.allow[0]", "profile.problem.open_rule", map[string]string{"rule": rule})}})
	}
	// Claude Code ignores a rule that names the main field (Permissions, "Match by input
	// parameter"); other fields and look-alikes stay valid.
	for _, rule := range []string{"Bash(command:rm *)", "PowerShell(command:Get-*)", "Read(file_path:/etc/*)", "Edit(file_path:x)", "Grep(path:src)", "WebFetch(url:https://x.dev)", "NotebookEdit(notebook_path:a.ipynb)"} {
		cases = append(cases, ruleCase{"agent.allow", "main field " + rule, with("[workspace.acme.agent]\nallow = ['" + rule + "']"),
			[]Problem{problem("workspace.acme.agent.allow[0]", "profile.problem.field_rule", map[string]string{"rule": rule})}})
	}
	// One leading slash anchors at the settings file, which squadrn keeps in its own folder.
	for _, rule := range []string{"Read(/src/**)", "Edit(/x.ts)", "Cd(/tmp)"} {
		cases = append(cases, ruleCase{"agent.allow", "anchored " + rule, with("[workspace.acme.agent]\nallow = ['" + rule + "']"),
			[]Problem{problem("workspace.acme.agent.allow[0]", "profile.problem.anchored_rule", map[string]string{"rule": rule})}})
	}
	for _, rule := range []string{
		"", "Bash( )", "Bash()", "bash(ls)", "Bash(ls", "Bash ls", "B*", "*", "mcp__github__get_issue(x)", "mcp__git hub__x",
	} {
		cases = append(cases, ruleCase{"agent.allow", "invalid " + rule, with("[workspace.acme.agent]\nallow = ['" + rule + "']"),
			[]Problem{problem("workspace.acme.agent.allow[0]", "profile.problem.rule", map[string]string{"rule": rule})}})
	}
	return cases
}

func domainCases() []ruleCase {
	var cases []ruleCase
	for _, d := range []string{"github.com", "*.npmjs.org", "localhost", "xn--bcher-kva.example", "a-b.c0.io", "*.com"} {
		cases = append(cases, ruleCase{"agent.domains", d, with("[workspace.acme.agent]\ndomains = ['" + d + "']"), nil})
	}
	for _, d := range []string{"https://github.com", "github.com/org", "github.com:443", "*", "*.", "-a.com", "a-.com", "a..b", "example.com.", "ex ample.com", "*.*.com", ""} {
		cases = append(cases, ruleCase{"agent.domains", "invalid " + d, with("[workspace.acme.agent]\ndomains = ['" + d + "']"),
			[]Problem{problem("workspace.acme.agent.domains[0]", "profile.problem.domain", map[string]string{"domain": d})}})
	}
	return cases
}

func tierCases() []ruleCase {
	codexTier := "[tier.codex]\nfast = \"gpt-6-luna\"\nbalanced = \"gpt-6.2-sol\"\ndeep = \"gpt-6.2-sol\""
	return []ruleCase{
		{"tier.claude", "complete table", base, nil},
		{"tier.claude", "missing tier", replaced("deep     = \"opus\"\n", ""), []Problem{problem("tier.claude.team.deep", "profile.problem.required", nil)}},
		{"tier.claude", "unknown plan", with("[tier.claude.gold]\nfast = \"haiku\""), []Problem{problem("tier.claude.gold", "profile.problem.plan_choice", nil)}},
		{"tier.claude", "unknown key", replaced("deep     = \"opus\"\n", "deep     = \"opus\"\nhuge = \"opus\"\n"), []Problem{problem("tier.claude.team.huge", "profile.problem.unknown_key", map[string]string{"line": "21"})}},
		{"tier.model", "opus on pro", strings.Replace(base+proProfile, "deep     = \"sonnet\"", "deep     = \"opus\"", 1), nil},
		{"tier.model", "full model name", replaced("deep     = \"opus\"", "deep     = \"claude-opus-5-5\""), nil},
		{"tier.model", "best, which subagents refuse", replaced("deep     = \"opus\"", "deep     = \"best\""), []Problem{problem("tier.claude.team.deep", "profile.problem.tier_model", nil)}},
		{"tier.model", "opusplan", replaced("deep     = \"opus\"", "deep     = \"opusplan\""), []Problem{problem("tier.claude.team.deep", "profile.problem.tier_model", nil)}},
		{"tier.model", "codex model", replaced("deep     = \"opus\"", "deep     = \"gpt-6\""), []Problem{problem("tier.claude.team.deep", "profile.problem.tier_model", nil)}},
		{"tier.codex", "complete table", with(codexTier), nil},
		{"tier.codex", "missing tier", with(strings.Replace(codexTier, "balanced = \"gpt-6.2-sol\"\n", "", 1)), []Problem{problem("tier.codex.balanced", "profile.problem.required", nil)}},
		{"tier.codex", "bad name", with(strings.Replace(codexTier, "\"gpt-6-luna\"", "\"GPT 6\"", 1)), []Problem{problem("tier.codex.fast", "profile.problem.codex_model", nil)}},
		{"tier.table", "tier.claude not a table", replaced("[tier.claude.team]\nfast     = \"haiku\"\nbalanced = \"sonnet\"\ndeep     = \"opus\"\n", "[tier]\nclaude = 1\n"), []Problem{
			problem("account.acme-claude.plan", "profile.problem.no_tier", map[string]string{"plan": "team"}),
			problem("tier.claude", "profile.problem.not_table", nil),
		}},
	}
}

// Every rule has at least one accepting and one rejecting case (M2 acceptance criterion).
func TestLoad_Rules(t *testing.T) {
	var all []ruleCase
	for _, group := range [][]ruleCase{ruleCases(), modelCases(), allowCases(), domainCases(), tierCases()} {
		all = append(all, group...)
	}
	accepts, rejects := map[string]int{}, map[string]int{}
	for _, tc := range all {
		if len(tc.want) == 0 {
			accepts[tc.rule]++
		} else {
			rejects[tc.rule]++
		}
		t.Run(tc.rule+"/"+tc.name, func(t *testing.T) {
			_, err := loadString(t, tc.doc)
			if len(tc.want) == 0 {
				if err != nil {
					t.Fatalf("Load() = %v, problems %+v; want it accepted", err, problemsOrNil(err))
				}
				return
			}
			if got := problemsOf(t, err); !slices.Equal(got, tc.want) {
				t.Fatalf("problems = %+v\nwant %+v", got, tc.want)
			}
		})
	}
	for rule := range accepts {
		if rejects[rule] == 0 {
			t.Errorf("rule %s has no rejecting case", rule)
		}
	}
	for rule := range rejects {
		if accepts[rule] == 0 {
			t.Errorf("rule %s has no accepting case", rule)
		}
	}
}

// Once a binary reads two schemas, an old one is told the whole range.
func TestSchemaProblem_Range(t *testing.T) {
	tests := []struct {
		n         int64
		want      string
		wantNewer bool
	}{
		{1, msg.Text("profile.problem.schema_old", map[string]string{"schema": "1", "min": "2", "max": "3"}), false},
		{2, "", false},
		{3, "", false},
		{4, msg.Text("profile.problem.schema_newer", map[string]string{"schema": "4", "max": "3"}), true},
	}
	for _, tt := range tests {
		if got, newer := schemaProblem(tt.n, 2, 3); got != tt.want || newer != tt.wantNewer {
			t.Errorf("schemaProblem(%d, 2, 3) = %q, %v; want %q, %v", tt.n, got, newer, tt.want, tt.wantNewer)
		}
	}
}

// Every problem sentence in the catalog is expected by some test, so a rule cannot lose its
// tests unnoticed. Rules label their cases themselves; this ties the labels to the catalog.
func TestLoad_EveryProblemKeyIsTested(t *testing.T) {
	catalog, err := os.ReadFile(filepath.Join("..", "msg", "catalog.go"))
	if err != nil {
		t.Fatal(err)
	}
	tests, err := filepath.Glob("*_test.go")
	if err != nil {
		t.Fatal(err)
	}
	var src strings.Builder
	for _, name := range tests {
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		src.Write(b)
	}
	keys := regexp.MustCompile(`"(profile\.problem\.[a-z_]+)"`).FindAllSubmatch(catalog, -1)
	if len(keys) == 0 {
		t.Fatal("no profile.problem keys found in the catalog")
	}
	for _, k := range keys {
		if !strings.Contains(src.String(), `"`+string(k[1])+`"`) {
			t.Errorf("%s has no test", k[1])
		}
	}
}

func TestLoad_SameDirThroughSymlink(t *testing.T) {
	home := t.TempDir()
	realDir := filepath.Join(home, "work", "acme")
	if err := os.MkdirAll(realDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realDir, filepath.Join(home, "acme-link")); err != nil {
		t.Fatal(err)
	}
	_, err := Load(writeProfile(t, with("[workspace.zz]\ndir = \"~/acme-link\"")), home)
	want := []Problem{problem("workspace.zz.dir", "profile.problem.same_dir", map[string]string{"name": "acme"})}
	if got := problemsOf(t, err); !slices.Equal(got, want) {
		t.Fatalf("problems = %+v, want %+v", got, want)
	}
}

func TestLoad_SameDirIgnoresCaseOnMacOS(t *testing.T) {
	_, err := loadString(t, with("[workspace.zz]\ndir = \"~/Work/ACME\""))
	if runtime.GOOS != "darwin" {
		if err != nil {
			t.Fatalf("Load() = %v; directories differing in case are distinct on %s", err, runtime.GOOS)
		}
		return
	}
	want := []Problem{problem("workspace.zz.dir", "profile.problem.same_dir", map[string]string{"name": "acme"})}
	if got := problemsOf(t, err); !slices.Equal(got, want) {
		t.Fatalf("problems = %+v, want %+v", got, want)
	}
}

// A directory this machine cannot resolve is compared as written, not reported.
func TestLoad_UnresolvableDirIsComparedAsWritten(t *testing.T) {
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, "file"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	p, err := Load(writeProfile(t, with("[workspace.zz]\ndir = \"~/file/sub\"")), home)
	if err != nil {
		t.Fatalf("Load() = %v, problems %+v", err, problemsOrNil(err))
	}
	if got := p.Workspaces["zz"].canonicalDir; got != filepath.Join(home, "file", "sub") {
		t.Errorf("canonical dir = %q, want it as written", got)
	}
}

func TestCheckRule_ControlCharactersAreInvalid(t *testing.T) {
	if checkRule("Bash(ls\n)") != ruleInvalid {
		t.Fatal("a rule with a newline was accepted")
	}
}
