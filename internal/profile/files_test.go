package profile

import (
	"errors"
	"strings"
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
	if invalid.Problems[0].Path != "defaults.secret_backend" || invalid.Problems[1].Path != "hook.sh" {
		t.Errorf("problems %v, want them sorted by path", invalid.Problems)
	}
	if _, err := Parse([]byte("schema = 1\n"), "/home/u", files[:1]); err != nil {
		t.Errorf("a data-only profile: %v", err)
	}
}

func TestTemplate_IsAValidProfile(t *testing.T) {
	doc := Template(SchemaURLFor("1.2.3"))
	if _, err := Parse([]byte(doc), "/home/u", []TreeEntry{{"100644", "squadrn.toml"}}); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(doc, "#:schema https://raw.githubusercontent.com/hoangthaininh/squadrn-cli/v1.2.3/schema/squadrn.schema.json\n") {
		t.Errorf("template starts with %q", strings.SplitN(doc, "\n", 2)[0])
	}
	if strings.Contains(doc, "secret_backend") {
		t.Error("template sets secret_backend, which nothing reads")
	}
}

// A release names the schema at its tag; any other build names main.
func TestSchemaURLFor(t *testing.T) {
	tag := func(ref string) string {
		return "https://raw.githubusercontent.com/hoangthaininh/squadrn-cli/" + ref + "/schema/squadrn.schema.json"
	}
	for version, want := range map[string]string{
		"1.2.3":                              tag("v1.2.3"),
		"v1.2.3":                             tag("v1.2.3"),
		"0.1.0-rc.1":                         tag("v0.1.0-rc.1"),
		"dev":                                SchemaURL,
		"(devel)":                            SchemaURL,
		"v0.0.0-20261209101010-abcdef123456": SchemaURL,
		"1.2.3+dirty":                        SchemaURL,
		"":                                   SchemaURL,
	} {
		if got := SchemaURLFor(version); got != want {
			t.Errorf("SchemaURLFor(%q) = %q, want %q", version, got, want)
		}
	}
	if SchemaURL != tag("main") {
		t.Errorf("SchemaURL = %q", SchemaURL)
	}
}

// With the files of a commit, a policy must be one of them; with none, only its form counts.
func TestParse_PolicyMustBeInTheCommit(t *testing.T) {
	doc := []byte("schema = 1\n[workspace.acme]\ndir = \"~/acme\"\npolicy = \"policies/acme.md\"\n")
	files := []TreeEntry{{"100644", "squadrn.toml"}}
	_, err := Parse(doc, "/home/u", files)
	var invalid *ValidationError
	if !errors.As(err, &invalid) || len(invalid.Problems) != 1 ||
		invalid.Problems[0] != (Problem{"workspace.acme.policy", msg.Text("profile.problem.policy_missing", nil)}) {
		t.Fatalf("Parse = %v, want policy_missing", err)
	}
	if _, err := Parse(doc, "/home/u", append(files, TreeEntry{"100644", "policies/acme.md"})); err != nil {
		t.Errorf("policy in the commit: %v", err)
	}
	if _, err := Parse(doc, "/home/u", nil); err != nil {
		t.Errorf("no commit: %v", err)
	}
}
