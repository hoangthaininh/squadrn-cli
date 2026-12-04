package profile

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// base is a minimal valid profile; each case appends tables to it.
const base = `schema = 1
[tier.claude.max]
fast = "haiku"
balanced = "sonnet"
deep = "best"
[account.me-claude]
agent = "claude"
plan = "max"
auth = "subscription"
[account.me-codex]
agent = "codex"
auth = "subscription"
`

// Every rule of "Hồ sơ: squadrn.toml" has at least one accepted and one rejected case.
func TestValidate_Rules(t *testing.T) {
	tests := []struct {
		name string
		src  string // appended to base; with schema in it, replaces base
		path string // empty: accepted
		msg  string
	}{
		// schema
		{"schema current", "", "", ""},
		{"schema missing", "schema-less", "schema", "missing, and required"},
		{"schema newer", "schema = 2", "schema", "schema 2 is newer than this squadrn reads; update squadrn"},
		{"schema zero", "schema = 0", "schema", "schema 0 is not supported; this squadrn reads schema 1"},

		// names
		{"account name ok", acct("acme-claude-ci", `agent = "claude"`, `plan = "max"`, `auth = "subscription"`), "", ""},
		{"account name uppercase", acct("Acme", `agent = "claude"`, `plan = "max"`, `auth = "subscription"`), "account.Acme", `"Acme" must be 2 to 32 lowercase letters, digits or dashes, starting with a letter`},
		{"account name too long", acct(strings.Repeat("a", 33), `agent = "codex"`, `auth = "subscription"`), "account." + strings.Repeat("a", 33), `"` + strings.Repeat("a", 33) + `" must be 2 to 32 lowercase letters, digits or dashes, starting with a letter`},
		{"workspace name starts with a digit", ws("1x", `dir = "~/x"`), "workspace.1x", `"1x" must be 2 to 32 lowercase letters, digits or dashes, starting with a letter`},

		// account fields
		{"agent missing", acct("x-claude", `plan = "max"`, `auth = "subscription"`), "account.x-claude.agent", "missing, and required"},
		{"claude plan missing", acct("x-claude", `agent = "claude"`, `auth = "subscription"`), "account.x-claude.plan", "missing, and required"},
		{"claude plan unknown", acct("x-claude", `agent = "claude"`, `plan = "free"`, `auth = "subscription"`), "account.x-claude.plan", `"free" is not one of: pro, max, team, enterprise, api`},
		{"codex plan optional", acct("x-codex", `agent = "codex"`, `auth = "subscription"`), "", ""},
		{"auth missing", acct("x-codex", `agent = "codex"`), "account.x-codex.auth", "missing, and required"},
		{"auth unknown", acct("x-codex", `agent = "codex"`, `auth = "oauth"`), "account.x-codex.auth", `"oauth" is not one of: subscription, api-key, wif`},
		{"api-key with reference", acct("x-codex", `agent = "codex"`, `auth = "api-key"`, `secret = "env:OPENAI_API_KEY"`), "", ""},
		{"api-key without secret", acct("x-codex", `agent = "codex"`, `auth = "api-key"`), "account.x-codex.secret", `auth "api-key" needs a secret reference`},
		{"secret value, not a reference", acct("x-codex", `agent = "codex"`, `auth = "api-key"`, `secret = "sk-live-123"`), "account.x-codex.secret", "secret must be a reference (pass:, keychain:, op://, env:), not a value"},
		{"secret without api-key", acct("x-codex", `agent = "codex"`, `auth = "subscription"`, `secret = "pass:x"`), "account.x-codex.secret", `secret is used only with auth "api-key"`},
		{"wif with plan api", acct("x-claude", `agent = "claude"`, `plan = "api"`, `auth = "wif"`) + tier("api", "haiku", "sonnet", "opus"), "", ""},
		{"wif without plan api", acct("x-claude", `agent = "claude"`, `plan = "max"`, `auth = "wif"`), "account.x-claude.auth", `auth "wif" needs plan "api"`},
		{"wif with secret", acct("x-claude", `agent = "claude"`, `plan = "api"`, `auth = "wif"`, `secret = "pass:x"`) + tier("api", "haiku", "sonnet", "opus"), "account.x-claude.secret", `secret is used only with auth "api-key"`},
		{"identity email", acct("x-codex", `agent = "codex"`, `auth = "subscription"`, `identity = "dev@acme.com"`), "", ""},
		{"identity not an email", acct("x-codex", `agent = "codex"`, `auth = "subscription"`, `identity = "dev"`), "account.x-codex.identity", `"dev" is not an email address`},

		// tiers
		{"plan without tier table", acct("x-claude", `agent = "claude"`, `plan = "team"`, `auth = "subscription"`), "account.x-claude.plan", `plan "team" needs a [tier.claude.team] table`},
		{"tier table incomplete", "[tier.claude.pro]\nfast = \"haiku\"\nbalanced = \"sonnet\"\n", "tier.claude.pro.deep", "missing, and required"},
		{"tier unknown key", tier("team", "haiku", "sonnet", "best") + "turbo = \"haiku\"\n", "tier.claude.team.turbo", "unknown key"},
		{"tier unknown plan", tier("free", "haiku", "sonnet", "sonnet"), "tier.claude.free", `"free" is not one of: pro, max, team, enterprise, api`},
		{"tier full model name", tier("team", "haiku", "claude-sonnet-5-5", "best"), "", ""},
		{"tier opusplan refused", tier("team", "haiku", "opusplan", "best"), "tier.claude.team.balanced", `"opusplan" is not a model alias or a full model name`},
		{"pro deep sonnet", tier("pro", "haiku", "sonnet", "sonnet"), "", ""},
		{"pro deep opus", tier("pro", "haiku", "sonnet", "opus"), "tier.claude.pro.deep", "the Pro plan cannot use Opus models"},
		{"pro deep best", tier("pro", "haiku", "sonnet", "best"), "tier.claude.pro.deep", "the Pro plan cannot use Opus models"},
		{"pro balanced full opus name", tier("pro", "haiku", "claude-opus-5-5", "sonnet"), "tier.claude.pro.balanced", "the Pro plan cannot use Opus models"},
		{"pro fast opus", tier("pro", "opus", "sonnet", "sonnet"), "tier.claude.pro.fast", "the Pro plan cannot use Opus models"},
		{"pro older opus name", tier("pro", "haiku", "sonnet", "claude-3-opus-20240229"), "tier.claude.pro.deep", "the Pro plan cannot use Opus models"},
		{"pro full sonnet name", tier("pro", "claude-haiku-5-5", "claude-sonnet-5-5", "claude-3-5-sonnet-20241022"), "", ""},
		{"pro workspace model opus", proWorkspace(`model = "opus[1m]"`), "workspace.wk.agent.model", "the Pro plan cannot use Opus models"},
		{"pro workspace advisor best", proWorkspace(`advisor = "best"`), "workspace.wk.agent.advisor", "the Pro plan cannot use Opus models"},
		{"pro workspace opusplan", proWorkspace(`model = "opusplan"`), "workspace.wk.agent.model", "the Pro plan cannot use Opus models"},
		{"pro workspace sonnet", proWorkspace(`model = "sonnet"`, `advisor = "claude-sonnet-5-5"`), "", ""},
		{"max workspace opus", ws("wk", `dir = "~/wk"`, `claude = "me-claude"`) + "[workspace.wk.agent]\nmodel = \"opus\"\n", "", ""},
		{"codex tier", "[tier.codex]\nfast = \"gpt-6-luna\"\nbalanced = \"gpt-6.2-sol\"\ndeep = \"gpt-6.2-sol\"\n", "", ""},
		{"codex tier incomplete", "[tier.codex]\nfast = \"gpt-6-luna\"\n", "tier.codex.balanced", "missing, and required"},
		{"codex tier with spaces", "[tier.codex]\nfast = \"gpt 6\"\nbalanced = \"a\"\ndeep = \"b\"\n", "tier.codex.fast", `"gpt 6" is not a model alias or a full model name`},

		// workspace keys
		{"workspace with both agents", ws("acme", `dir = "~/work/acme"`, `claude = "me-claude"`, `codex = "me-codex"`), "", ""},
		{"workspace without agents", ws("blocked", `dir = "/srv/blocked"`), "", ""},
		{"workspace dir missing", ws("acme", `claude = "me-claude"`), "workspace.acme.dir", "missing, and required"},
		{"workspace account missing", ws("acme", `dir = "~/a"`, `claude = "nobody"`), "workspace.acme.claude", `account "nobody" does not exist`},
		{"workspace account of the other agent", ws("acme", `dir = "~/a"`, `claude = "me-codex"`), "workspace.acme.claude", `account "me-codex" is for codex, not claude`},
		{"workspace codex of the other agent", ws("acme", `dir = "~/a"`, `codex = "me-claude"`), "workspace.acme.codex", `account "me-claude" is for claude, not codex`},
		{"nested unknown key", agent(`foo = 1`), "workspace.wk.agent.foo", "unknown key"},
		{"workspace dir relative", ws("acme", `dir = "work/acme"`), "workspace.acme.dir", `"work/acme" is not an absolute path or a path under ~/`},
		{"nested workspaces", ws("code", `dir = "~/code"`) + ws("globex", `dir = "~/code/globex"`), "", ""},
		{"sibling prefix is not the same dir", ws("acme", `dir = "~/work/acme"`) + ws("old", `dir = "~/work/acme-old"`), "", ""},
		{"same dir twice", ws("a", `dir = "~/work/acme"`) + ws("b", `dir = "/home/you/work/acme/"`), "workspace.b.dir", `same directory as workspace "a"`},

		// agent settings
		{"effort ok", agent(`effort = "xhigh"`), "", ""},
		{"effort unknown", agent(`effort = "extreme"`), "workspace.wk.agent.effort", `"extreme" is not one of: low, medium, high, xhigh, max`},
		{"tier ok", agent(`tier = "deep"`), "", ""},
		{"tier unknown", agent(`tier = "huge"`), "workspace.wk.agent.tier", `"huge" is not one of: fast, balanced, deep`},
		{"toolchains ok", agent(`toolchains = ["pnpm", "npm", "yarn", "bun", "go", "uv"]`), "", ""},
		{"toolchain unknown", agent(`toolchains = ["go", "cargo"]`), "workspace.wk.agent.toolchains[1]", `"cargo" is not one of: pnpm, npm, yarn, bun, go, uv`},
		{"model alias with context", agent(`model = "opus[1m]"`, `advisor = "opus"`), "", ""},
		{"model with spaces", agent(`model = "claude opus"`), "workspace.wk.agent.model", `"claude opus" is not a model alias or a full model name`},
		{"domains ok", agent(`domains = ["github.com", "*.npmjs.org", "binaries.prisma.sh"]`), "", ""},
		{"domain with scheme", agent(`domains = ["https://github.com"]`), "workspace.wk.agent.domains[0]", `"https://github.com" is not a bare domain name such as github.com or *.npmjs.org`},
		{"domain with path", agent(`domains = ["github.com/acme"]`), "workspace.wk.agent.domains[0]", `"github.com/acme" is not a bare domain name such as github.com or *.npmjs.org`},
		{"domain with port", agent(`domains = ["github.com:443"]`), "workspace.wk.agent.domains[0]", `"github.com:443" is not a bare domain name such as github.com or *.npmjs.org`},
		{"domain single label and punycode", agent(`domains = ["localhost", "example.xn--p1ai"]`), "", ""},
		{"domain bare wildcard", agent(`domains = ["*"]`), "workspace.wk.agent.domains[0]", `"*" is not a bare domain name such as github.com or *.npmjs.org`},
		{"allow ok", agent(`allow = ["Bash(pnpm db:status *)", "WebFetch(domain:github.com)", "mcp__plane__list_projects", "Read(src/**)", "Edit(/srv/app/**)"]`), "", ""},
		{"allow Read(**)", agent(`allow = ["Read(**)"]`), "workspace.wk.agent.allow[0]", `"Read(**)" allows every use of the tool`},
		{"allow Edit(//**)", agent(`allow = ["Edit(//**)"]`), "workspace.wk.agent.allow[0]", `"Edit(//**)" allows every use of the tool`},
		{"allow Read(~/**)", agent(`allow = ["Read(~/**)"]`), "workspace.wk.agent.allow[0]", `"Read(~/**)" allows every use of the tool`},
		{"allow any domain", agent(`allow = ["WebFetch(domain:*)"]`), "workspace.wk.agent.allow[0]", `"WebFetch(domain:*)" allows every use of the tool`},
		{"allow MCP without a server", agent(`allow = ["mcp____list"]`), "workspace.wk.agent.allow[0]", `"mcp____list" allows every use of the tool`},
		{"allow blank specifier", agent(`allow = ["Bash( )"]`), "workspace.wk.agent.allow[0]", `"Bash( )" is not a permission rule such as Bash(go test *)`},
		{"allow bare Bash", agent(`allow = ["Bash"]`), "workspace.wk.agent.allow[0]", `"Bash" allows every use of the tool`},
		{"allow Bash(*)", agent(`allow = ["Bash(*)"]`), "workspace.wk.agent.allow[0]", `"Bash(*)" allows every use of the tool`},
		{"allow Read(:*)", agent(`allow = ["Read( :* )"]`), "workspace.wk.agent.allow[0]", `"Read( :* )" allows every use of the tool`},
		{"allow whole MCP server", agent(`allow = ["mcp__plane"]`), "workspace.wk.agent.allow[0]", `"mcp__plane" allows every use of the tool`},
		{"allow not a rule", agent(`allow = ["rm -rf /"]`), "workspace.wk.agent.allow[0]", `"rm -rf /" is not a permission rule such as Bash(go test *)`},
		{"allow empty specifier", agent(`allow = ["Bash()"]`), "workspace.wk.agent.allow[0]", `"Bash()" is not a permission rule such as Bash(go test *)`},

		// gate
		{"gate timeout at the limit", gate(`timeout = "180s"`), "", ""},
		{"gate timeout over the limit", gate(`timeout = "3m1s"`), "workspace.wk.gate.timeout", "3m1s is over the 180s limit of the Stop hook"},
		{"gate timeout not a duration", gate(`timeout = "90"`), "workspace.wk.gate.timeout", `"90" is not a positive duration such as 90s`},
		{"gate timeout negative", gate(`timeout = "-5s"`), "workspace.wk.gate.timeout", `"-5s" is not a positive duration such as 90s`},

		// defaults
		{"secret backend ok", "[defaults]\nsecret_backend = \"onepassword\"\n", "", ""},
		{"secret backend unknown", "[defaults]\nsecret_backend = \"vault\"\n", "defaults.secret_backend", `"vault" is not one of: pass, keychain, onepassword, env`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src := base + tt.src
			switch {
			case tt.src == "schema-less":
				src = strings.TrimPrefix(base, "schema = 1\n")
			case strings.HasPrefix(tt.src, "schema ="):
				src = tt.src + "\n" + strings.TrimPrefix(base, "schema = 1\n")
			}

			_, err := parse([]byte(src), home)

			if tt.path == "" {
				if err != nil {
					t.Fatalf("rejected: %v\n%+v", err, problemsOf(err))
				}
				return
			}
			got := problemsOf(err)
			for _, p := range got {
				if p.Path == tt.path && p.Message == tt.msg {
					return
				}
			}
			t.Fatalf("problems = %+v\nwant %s: %s", got, tt.path, tt.msg)
		})
	}
}

// A secret that is not a reference may be the secret itself: it is never echoed.
func TestValidate_SecretValueIsNotEchoed(t *testing.T) {
	_, err := parse([]byte(base+acct("x-codex", `agent = "codex"`, `auth = "api-key"`, `secret = "sk-live-123"`)), home)

	for _, p := range problemsOf(err) {
		if strings.Contains(p.Message, "sk-live-123") || strings.Contains(p.Path, "sk-live-123") {
			t.Fatalf("problem echoes the secret: %+v", p)
		}
	}
}

// A problem found twice is reported once.
func TestValidate_RepeatedProblemsAreReportedOnce(t *testing.T) {
	v := &validator{}
	v.add("schema", "x")
	v.add("schema", "x")
	if got := v.err().Problems; len(got) != 1 {
		t.Fatalf("problems = %+v", got)
	}
}

// The directory is stored expanded and clean; one that cannot be resolved on this machine
// is still accepted, since the profile may be shared with others.
func TestValidate_Dir(t *testing.T) {
	h := t.TempDir()
	if err := os.WriteFile(filepath.Join(h, "file"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	src := "schema = 1\n" + ws("aa", `dir = "~/code/acme/"`) + ws("bb", `dir = "~/file/proj"`)

	p, err := parse([]byte(src), h)
	if err != nil {
		t.Fatalf("parse: %v\n%+v", err, problemsOf(err))
	}
	if got := p.Workspaces["aa"].Dir; got != filepath.Join(h, "code", "acme") {
		t.Fatalf("Dir = %q", got)
	}
	if got := p.Workspaces["bb"].Dir; got != filepath.Join(h, "file", "proj") {
		t.Fatalf("Dir = %q", got)
	}
}

// On macOS two spellings of one directory are the same directory.
func TestValidate_SameDirFoldsCaseOnDarwin(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("case folding applies on darwin only")
	}
	_, err := parse([]byte(base+ws("aa", `dir = "~/work/acme"`)+ws("bb", `dir = "~/Work/ACME"`)), home)

	if got := problemsOf(err); len(got) != 1 || got[0].Path != "workspace.bb.dir" {
		t.Fatalf("problems = %+v", got)
	}
}

// An account with an unknown agent is reported once, on the account, not again on every
// workspace that uses it.
func TestValidate_UnknownAgentIsReportedOnce(t *testing.T) {
	src := base + acct("x-gemini", `agent = "gemini"`, `auth = "subscription"`) + ws("acme", `dir = "~/a"`, `claude = "x-gemini"`)

	if got := problemsOf(mustFail(src)); len(got) != 1 || got[0].Path != "account.x-gemini.agent" {
		t.Fatalf("problems = %+v", got)
	}
}

func problemsOf(err error) []Problem {
	if ve, ok := err.(*ValidationError); ok { //nolint:errorlint // parse returns the type itself
		return ve.Problems
	}
	return nil
}

func acct(name string, lines ...string) string {
	return "[account." + name + "]\n" + strings.Join(lines, "\n") + "\n"
}

func ws(name string, lines ...string) string {
	return "[workspace." + name + "]\n" + strings.Join(lines, "\n") + "\n"
}

func agent(lines ...string) string {
	return ws("wk", `dir = "~/wk"`) + "[workspace.wk.agent]\n" + strings.Join(lines, "\n") + "\n"
}

func gate(lines ...string) string {
	return ws("wk", `dir = "~/wk"`) + "[workspace.wk.gate]\n" + strings.Join(lines, "\n") + "\n"
}

// proWorkspace is a workspace bound to a Pro account, with the given agent settings.
func proWorkspace(lines ...string) string {
	return acct("me-pro", `agent = "claude"`, `plan = "pro"`, `auth = "subscription"`) +
		tier("pro", "haiku", "sonnet", "sonnet") +
		ws("wk", `dir = "~/wk"`, `claude = "me-pro"`) + "[workspace.wk.agent]\n" + strings.Join(lines, "\n") + "\n"
}

func tier(plan, fast, balanced, deep string) string {
	return "[tier.claude." + plan + "]\nfast = \"" + fast + "\"\nbalanced = \"" + balanced + "\"\ndeep = \"" + deep + "\"\n"
}
