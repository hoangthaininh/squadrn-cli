package profile

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/spectest"
)

// base is the smallest valid profile; rule tests append tables to it.
const base = `schema = 1

[account.acme-claude]
agent = "claude"
plan  = "team"
auth  = "subscription"

[account.acme-codex]
agent = "codex"
auth  = "subscription"

[workspace.acme]
dir    = "~/work/acme"
claude = "acme-claude"
codex  = "acme-codex"

[tier.claude.team]
fast     = "haiku"
balanced = "sonnet"
deep     = "opus"
`

func writeProfile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "squadrn.toml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func loadString(t *testing.T, content string) (*Profile, error) {
	t.Helper()
	return Load(writeProfile(t, content), t.TempDir())
}

func problemsOf(t *testing.T, err error) []Problem {
	t.Helper()
	var ve *ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("error = %v, want *ValidationError", err)
	}
	return ve.Problems
}

func errorCode(err error) string {
	var e *msg.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func TestLoad_BaseProfileIsValid(t *testing.T) {
	p, err := loadString(t, base)
	if err != nil {
		t.Fatalf("Load() = %v, problems %+v", err, problemsOrNil(err))
	}
	if p.Schema != 1 || len(p.Accounts) != 2 || len(p.Workspaces) != 1 {
		t.Fatalf("Load() = %+v", p)
	}
	acct := p.Accounts["acme-claude"]
	if acct.Name != "acme-claude" || acct.Agent != AgentClaude || acct.Plan != "team" || acct.Auth != AuthSubscription {
		t.Errorf("account = %+v", acct)
	}
	ws := p.Workspaces["acme"]
	if ws.Name != "acme" || !filepath.IsAbs(ws.Dir) || !strings.HasSuffix(ws.Dir, filepath.Join("work", "acme")) {
		t.Errorf("workspace = %+v", ws)
	}
}

func problemsOrNil(err error) []Problem {
	var ve *ValidationError
	if errors.As(err, &ve) {
		return ve.Problems
	}
	return nil
}

func TestLoad_ReportsEveryProblemSorted(t *testing.T) {
	doc := strings.Replace(base, `plan  = "team"`, `plan  = "gold"`, 1) + `
[workspace.zeta]
dir = "relative/dir"

[defaults]
secret_backend = "vault"
`
	_, err := loadString(t, doc)
	problems := problemsOf(t, err)
	want := []Problem{
		{"account.acme-claude.plan", msg.Text("profile.problem.plan_choice", nil)},
		{"defaults.secret_backend", msg.Text("profile.problem.backend_choice", nil)},
		{"workspace.zeta.dir", msg.Text("profile.problem.relative_dir", nil)},
	}
	if !slices.Equal(problems, want) {
		t.Fatalf("problems = %+v, want %+v", problems, want)
	}
	if errorCode(err) != "profile.invalid" || err.Error() != "profile has 3 problems" {
		t.Errorf("error = %q (%s), want profile.invalid with 3 problems", err, errorCode(err))
	}
}

func TestLoad_MissingFileIsProfileNotFound(t *testing.T) {
	_, err := Load(filepath.Join(t.TempDir(), "squadrn.toml"), t.TempDir())
	if errorCode(err) != "profile.not_found" {
		t.Fatalf("error = %v, want profile.not_found", err)
	}
}

func TestLoad_UnreadableFileIsIOFailed(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads any file")
	}
	path := writeProfile(t, base)
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	_, err := Load(path, t.TempDir())
	if errorCode(err) != "state.io_failed" {
		t.Fatalf("error = %v, want state.io_failed", err)
	}
}

func TestLoad_SyntaxErrorHasLineAndColumn(t *testing.T) {
	_, err := loadString(t, "schema = 1\n\n[account.x\nagent = \"claude\"\n")
	problems := problemsOf(t, err)
	if len(problems) != 1 {
		t.Fatalf("problems = %+v, want exactly one", problems)
	}
	// The catalog sentence with the column and reason left open: both come from go-toml.
	shape := regexp.QuoteMeta(msg.Text("profile.problem.syntax", map[string]string{"line": "3", "column": "COLUMN", "reason": "REASON"}))
	shape = strings.NewReplacer("COLUMN", `\d+`, "REASON", ".+").Replace(shape)
	if !regexp.MustCompile("^" + shape + "$").MatchString(problems[0].Message) {
		t.Errorf("message = %q, want line 3 and a column", problems[0].Message)
	}
}

func TestLoad_DuplicateTableIsOneProblem(t *testing.T) {
	_, err := loadString(t, base+"\n[account.acme-codex]\nagent = \"codex\"\n")
	problems := problemsOf(t, err)
	if len(problems) != 1 || !strings.HasPrefix(problems[0].Message, "line 22, column") {
		t.Fatalf("problems = %+v, want one on line 22", problems)
	}
}

// Type errors are squadrn's own sentences; go-toml's wording names Go types.
func TestLoad_TypeErrorsUseOwnWords(t *testing.T) {
	doc := strings.Replace(base, "schema = 1", `schema = "1"`, 1) + `
[[workspace.list]]
dir = "~/x"

[workspace.acme.agent]
code_mode = "yes"
allow = ["Bash(go test *)", 3]
toolchains = "go"
`
	doc = strings.Replace(doc, `auth  = "subscription"`, `auth  = 1`, 1)
	_, err := loadString(t, doc)
	problems := problemsOf(t, err)
	want := []Problem{
		{"account.acme-claude.auth", msg.Text("profile.problem.not_string", nil)},
		{"schema", msg.Text("profile.problem.not_integer", nil)},
		{"workspace.acme.agent.allow", msg.Text("profile.problem.not_list", nil)},
		{"workspace.acme.agent.code_mode", msg.Text("profile.problem.not_bool", nil)},
		{"workspace.acme.agent.toolchains", msg.Text("profile.problem.not_list", nil)},
		{"workspace.list", msg.Text("profile.problem.not_table", nil)},
	}
	if !slices.Equal(problems, want) {
		t.Fatalf("problems = %+v, want %+v", problems, want)
	}
	for _, p := range problems {
		for _, goWord := range []string{"Go ", "int64", "interface", "[]"} {
			if strings.Contains(p.Message, goWord) {
				t.Errorf("message %q names a Go type", p.Message)
			}
		}
	}
}

func TestLoad_UnknownKeyNamesItsLine(t *testing.T) {
	doc := base + `
[workspace.acme.gate]
comand = "make check"

[workspace.globex]
dir = "~/globex"
agent = { model = "sonnet", effrt = "high" }
`
	doc = strings.Replace(doc, "schema = 1", "schema = 1\nversion = 2", 1)
	_, err := loadString(t, doc)
	problems := problemsOf(t, err)
	want := []Problem{
		{"version", msg.Text("profile.problem.unknown_key", map[string]string{"line": "2"})},
		{"workspace.acme.gate.comand", msg.Text("profile.problem.unknown_key", map[string]string{"line": "24"})},
		{"workspace.globex.agent.effrt", msg.Text("profile.problem.unknown_key", map[string]string{"line": "28"})},
	}
	if !slices.Equal(problems, want) {
		t.Fatalf("problems = %+v, want %+v", problems, want)
	}
}

// INV-6: a secret value pasted where a reference belongs is never echoed.
func TestLoad_NeverEchoesSecretValue(t *testing.T) {
	const value = "sk-ant-api03-SECRETVALUE"
	for _, auth := range []string{"api-key", "subscription", "wif"} {
		doc := base + `
[account.leak-codex]
agent  = "codex"
auth   = "` + auth + `"
secret = "` + value + `"
`
		_, err := loadString(t, doc)
		problems := problemsOf(t, err)
		if len(problems) != 1 || problems[0].Path != "account.leak-codex.secret" {
			t.Errorf("auth %s: problems = %+v, want one on the secret", auth, problems)
		}
		for _, p := range problems {
			if strings.Contains(p.Path+p.Message+err.Error(), value) {
				t.Errorf("auth %s: problem %+v echoes the secret value", auth, p)
			}
		}
	}
}

func TestLoad_PathEscapesControlCharacters(t *testing.T) {
	_, err := loadString(t, base+"\n[workspace.\"a\\u001bb\"]\ndir = \"~/x\"\n")
	problems := problemsOf(t, err)
	if len(problems) != 1 || problems[0].Path != `workspace.a\x1bb` {
		t.Fatalf("problems = %+v, want the name escaped", problems)
	}
}

// secret_backend is reserved: without it the profile has none, whatever the system.
func TestLoad_NoDefaultSecretBackend(t *testing.T) {
	p, err := loadString(t, base)
	if err != nil {
		t.Fatal(err)
	}
	if p.Defaults.SecretBackend != "" {
		t.Errorf("SecretBackend = %q, want none", p.Defaults.SecretBackend)
	}
}

// The sample profile in the spec must stay valid.
func TestLoad_SpecSampleParses(t *testing.T) {
	_, block, ok := strings.Cut(spectest.Section(t, "### Hồ sơ: `squadrn.toml`"), "```toml\n")
	if !ok {
		t.Fatal("profile section has no toml block")
	}
	block, _, _ = strings.Cut(block, "```")
	home := t.TempDir()
	p, err := Load(writeProfile(t, block), home)
	if err != nil {
		t.Fatalf("Load(spec sample) = %v, problems %+v", err, problemsOrNil(err))
	}
	if len(p.Accounts) != 6 || len(p.Workspaces) != 3 {
		t.Errorf("sample has %d accounts and %d workspaces, want 6 and 3", len(p.Accounts), len(p.Workspaces))
	}
	if pool := p.Workspaces["personal"].Pool(AgentClaude); len(pool) != 2 || p.Workspaces["personal"].Default(AgentClaude) != pool[0] {
		t.Errorf("personal pool = %v, default %q", pool, p.Workspaces["personal"].Default(AgentClaude))
	}
	ws, ok := p.WorkspaceFor(filepath.Join(home, "code", "globex", "api"))
	if !ok || ws.Name != "globex" {
		t.Errorf("WorkspaceFor(~/code/globex/api) = %q, %v, want globex", ws.Name, ok)
	}
	acme := p.Workspaces["acme"]
	if acme.Gate.Timeout.Seconds() != 90 || acme.Agent.Effort != "high" || len(acme.Agent.Domains) != 2 {
		t.Errorf("acme = %+v", acme)
	}
}

func TestLoad_SampleFixtureParses(t *testing.T) {
	if _, err := Load(filepath.Join("testdata", "sample.toml"), t.TempDir()); err != nil {
		t.Fatalf("Load(sample.toml) = %v, problems %+v", err, problemsOrNil(err))
	}
}

func TestValidationError_UnwrapsToProfileInvalid(t *testing.T) {
	err := error(&ValidationError{Problems: []Problem{{"schema", "is required"}}})
	if errorCode(err) != "profile.invalid" || err.Error() != "profile has 1 problem" {
		t.Fatalf("error = %q (%s)", err, errorCode(err))
	}
}

// A workspace's pools are shared with the loaded profile, so sqd run --account, which narrows
// one to a single account, must not write into them.
func TestSetAccount_LeavesTheProfileAlone(t *testing.T) {
	ws := Workspace{Pools: map[Agent][]string{AgentClaude: {"a", "b"}, AgentCodex: {"c"}}}
	one := ws
	one.SetAccount(AgentClaude, "z")
	if got := one.AccountNames(); !slices.Equal(got, []string{"z", "c"}) {
		t.Errorf("after SetAccount: %v", got)
	}
	if got := ws.AccountNames(); !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Errorf("SetAccount changed the original: %v", got)
	}
	var none Workspace
	none.SetAccount(AgentCodex, "c")
	if none.Default(AgentCodex) != "c" || none.Default(AgentClaude) != "" {
		t.Errorf("from no pools: %+v", none.Pools)
	}
}
