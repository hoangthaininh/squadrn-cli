package profile

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

const home = "/home/you"

func TestLoad_SampleProfile(t *testing.T) {
	p, err := Load(filepath.Join("testdata", "sample.toml"), home)
	if err != nil {
		t.Fatalf("Load(sample) = %v", err)
	}

	if p.Schema != 1 || p.Defaults.SecretBackend != "pass" || len(p.Accounts) != 5 || len(p.Workspaces) != 3 {
		t.Fatalf("profile = %+v", p)
	}
	acme := p.Workspaces["acme"]
	if acme.Dir != "/home/you/work/acme" || acme.Claude != "acme-claude" || acme.Codex != "acme-codex" ||
		acme.Gate.Timeout != 90*time.Second || acme.Agent.Effort != "high" || len(acme.Agent.Toolchains) != 2 {
		t.Fatalf("workspace acme = %+v", acme)
	}
	if ci := p.Accounts["acme-codex-ci"]; ci.Secret != "pass:openai/acme-ci" || ci.Auth != AuthAPIKey {
		t.Fatalf("account acme-codex-ci = %+v", ci)
	}
	if !p.Workspaces["personal"].Agent.CodeMode || p.Workspaces["personal"].Agent.Tier != TierBalanced {
		t.Fatalf("workspace personal = %+v", p.Workspaces["personal"])
	}
}

// The sample in the spec itself stays valid, so the documentation never shows a broken profile.
func TestLoad_SpecSampleIsValid(t *testing.T) {
	spec, err := os.ReadFile(filepath.Join("..", "..", "docs", "spec.md"))
	if err != nil {
		t.Fatal(err)
	}
	for block := range strings.SplitSeq(string(spec), "```toml\n") {
		src, _, _ := strings.Cut(block, "```")
		if !strings.Contains(src, "[account.acme-claude-ci]") {
			continue
		}
		if _, err := parse([]byte(src), home); err != nil {
			t.Fatalf("spec sample: %v\n%+v", err, problemsOf(err))
		}
		return
	}
	t.Fatal("spec sample profile not found")
}

func TestLoad_MissingFileIsProfileNotFound(t *testing.T) {
	path := filepath.Join(t.TempDir(), "squadrn.toml")

	_, err := Load(path, home)

	var e *msg.Error
	if !errors.As(err, &e) || e.Code != "profile.not_found" || e.Args["path"] != path {
		t.Fatalf("Load() = %v, want profile.not_found", err)
	}
}

func TestLoad_UnreadableFileIsIOFailed(t *testing.T) {
	_, err := Load(t.TempDir(), home) // a directory

	var e *msg.Error
	if !errors.As(err, &e) || e.Code != "state.io_failed" {
		t.Fatalf("Load() = %v, want state.io_failed", err)
	}
}

// Without [defaults], secrets live in the platform's own store, as "Đa nền tảng" says.
func TestLoad_DefaultSecretBackendFollowsThePlatform(t *testing.T) {
	p, err := parse([]byte("schema = 1\n"), home)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"darwin": "keychain"}[runtime.GOOS]
	if want == "" {
		want = "pass"
	}
	if p.Defaults.SecretBackend != want {
		t.Fatalf("SecretBackend = %q, want %q", p.Defaults.SecretBackend, want)
	}
}

// Every problem is reported at once, sorted by path, and the error carries profile.invalid.
func TestLoad_ReportsEveryProblemSorted(t *testing.T) {
	src := `schema = 1
bogus = true
[account.Bad_Name]
agent = "gemini"
auth = "subscription"
[workspace.acme]
dir = "rel/path"
claude = "nobody"
`
	_, err := parse([]byte(src), home)

	got := problems(t, err)
	want := []Problem{
		{"account.Bad_Name", `"Bad_Name" must be 2 to 32 lowercase letters, digits or dashes, starting with a letter`},
		{"account.Bad_Name.agent", `"gemini" is not one of: claude, codex`},
		{"bogus", "unknown key"},
		{"workspace.acme.claude", `account "nobody" does not exist`},
		{"workspace.acme.dir", `"rel/path" is not an absolute path or a path under ~/`},
	}
	if len(got) != len(want) {
		t.Fatalf("problems =\n%v\nwant\n%v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("problem %d = %+v, want %+v", i, got[i], want[i])
		}
	}
	var e *msg.Error
	if !errors.As(err, &e) || e.Code != "profile.invalid" || err.Error() != "profile has 5 problems" {
		t.Fatalf("error = %v, want profile.invalid with 5 problems", err)
	}
}

func TestLoad_SyntaxErrorHasPosition(t *testing.T) {
	_, err := parse([]byte("schema = 1\n[account.x\n"), home)

	got := problems(t, err)
	if len(got) != 1 || got[0].Path != "" || !strings.HasPrefix(got[0].Message, "invalid TOML at line 2, column ") {
		t.Fatalf("problems = %+v", got)
	}
}

// A wrong type names the key and position, not the Go types the library mentions.
// A wrong value type names the key in squadrn's words; the library's, which name Go types,
// never reach the user. Both of the library's phrasings are covered.
func TestLoad_TypeErrors(t *testing.T) {
	tests := []struct{ src, path, msg string }{
		{"schema = \"1\"\n", "schema", "wrong type of value at line 1, column 10"},
		{"schema = 1\n[defaults.secret_backend]\n", "", "wrong type of value at line 2, column 2"},
	}
	for _, tt := range tests {
		got := problems(t, mustFail(tt.src))
		if len(got) != 1 || got[0].Message != tt.msg || tt.path != "" && got[0].Path != tt.path {
			t.Errorf("%q: problems = %+v, want %s: %s", tt.src, got, tt.path, tt.msg)
		}
	}
}

// Table names go into problem paths escaped, so a crafted name cannot drive the terminal.
func TestLoad_EscapesProblemPaths(t *testing.T) {
	src := "schema = 1\n[account.\"x\\u001b]0;pwned\"]\nagent = \"codex\"\nauth = \"subscription\"\n[\"bad\\u0007\"]\n"

	for _, p := range problems(t, mustFail(src)) {
		if strings.ContainsFunc(p.Path+p.Message, unicode.IsControl) {
			t.Fatalf("problem holds a control character: %q", p)
		}
	}
}

func mustFail(src string) error {
	_, err := parse([]byte(src), home)
	return err
}

func problems(t *testing.T, err error) []Problem {
	t.Helper()
	var ve *ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("error = %v, want *ValidationError", err)
	}
	return ve.Problems
}

func FuzzProfileLoad(f *testing.F) {
	b, err := os.ReadFile(filepath.Join("testdata", "sample.toml"))
	if err != nil {
		f.Fatal(err)
	}
	f.Add(string(b))
	f.Add("schema = 1\n[workspace.a]\ndir = \"~/\\u0000\"\n")
	f.Add("schema = 99")
	f.Fuzz(func(t *testing.T, src string) {
		p, err := parse([]byte(src), home)
		if err == nil {
			if p == nil {
				t.Fatal("nil profile without an error")
			}
			return
		}
		var ve *ValidationError
		if !errors.As(err, &ve) {
			t.Fatalf("error = %v, want *ValidationError", err)
		}
		if len(ve.Problems) == 0 {
			t.Fatal("ValidationError without problems")
		}
		for _, p := range ve.Problems {
			if strings.ContainsFunc(p.Path+p.Message, unicode.IsControl) {
				t.Fatalf("problem holds a control character: %q", p)
			}
		}
	})
}
