package profile

import (
	"errors"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

func TestCheckFiles(t *testing.T) {
	cases := []struct {
		entry TreeEntry
		key   string // "" when the path is data
	}{
		{TreeEntry{"100644", "squadrn.toml"}, ""},
		{TreeEntry{"100644", "AGENTS.md"}, ""},
		{TreeEntry{"100644", "README.md"}, ""},
		{TreeEntry{"100644", "policies/acme.md"}, ""},
		{TreeEntry{"100644", "policies/.md"}, "profile.problem.not_data"},
		{TreeEntry{"100644", "policies/deep/acme.md"}, "profile.problem.not_data"},
		{TreeEntry{"100644", ".gitignore"}, "profile.problem.not_data"},
		{TreeEntry{"100644", "install.sh"}, "profile.problem.not_data"},
		{TreeEntry{"100755", "README.md"}, "profile.problem.executable"},
		{TreeEntry{"120000", "AGENTS.md"}, "profile.problem.link"},
		{TreeEntry{"160000", "README.md"}, "profile.problem.not_data"},
	}
	for _, c := range cases {
		got := CheckFiles([]TreeEntry{c.entry})
		want := 0
		if c.key != "" {
			want = 1
		}
		if len(got) != want {
			t.Errorf("%v: %d problems, want %d", c.entry, len(got), want)
			continue
		}
		if want == 1 && got[0].Message != msg.Text(c.key, nil) {
			t.Errorf("%v: %q, want %s", c.entry, got[0].Message, c.key)
		}
	}
}

func TestParse_ListsFileAndRuleProblemsTogether(t *testing.T) {
	files := []TreeEntry{{"100644", "squadrn.toml"}, {"100755", "hook.sh"}}
	_, err := Parse([]byte("schema = 1\n[defaults]\nsecret_backend = \"vault\"\n"), "/home/u", files)
	var invalid *ValidationError
	if !errors.As(err, &invalid) || len(invalid.Problems) != 2 {
		t.Fatalf("Parse = %v, want 2 problems", err)
	}
	if invalid.Problems[0].Path != "hook.sh" {
		t.Errorf("first problem %v, want the file first", invalid.Problems[0])
	}
	if _, err := Parse([]byte("schema = 1\n"), "/home/u", files[:1]); err != nil {
		t.Errorf("a data-only profile: %v", err)
	}
}

func TestTemplate_IsAValidProfile(t *testing.T) {
	for _, backend := range []string{"keychain", "pass"} {
		p, err := Parse([]byte(Template(backend)), "/home/u", nil)
		if err != nil {
			t.Fatalf("%s: %v", backend, err)
		}
		if string(p.Defaults.SecretBackend) != backend {
			t.Errorf("secret_backend = %q, want %q", p.Defaults.SecretBackend, backend)
		}
	}
}
