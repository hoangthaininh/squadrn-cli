package assets

import (
	"encoding/json"
	"io/fs"
	"strings"
	"testing"
)

func TestAssets_IncludesPluginManifest(t *testing.T) {
	data, err := fs.ReadFile(Plugins(), "squadrn-core/.claude-plugin/plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct{ Name string }
	if err := json.Unmarshal(data, &manifest); err != nil || manifest.Name != "squadrn-core" {
		t.Fatalf("plugin.json = %s (%v)", data, err)
	}
}

func TestAssets_IncludesHooksTemplate(t *testing.T) {
	data, err := fs.ReadFile(Plugins(), "squadrn-core/hooks/hooks.json.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"guard-workspace", "guard-bash", "gate-typecheck", "notify-limit", "track-session"} {
		if !strings.Contains(string(data), "{{.Binary}} internal hook "+name+`"`) {
			t.Fatalf("hooks.json.tmpl does not run %s:\n%s", name, data)
		}
	}
	if _, err := fs.Stat(Plugins(), "squadrn-core/hooks/hooks.json"); err == nil {
		t.Fatal("a rendered hooks.json is embedded; only the template belongs in the binary")
	}
}

func TestAssets_ExcludesEvals(t *testing.T) {
	if _, err := fs.Stat(Plugins(), "squadrn-core/evals"); err == nil {
		t.Fatal("evals/ is embedded; it must stay out of the binary")
	}
}

// The frontmatter of both skills is the spec's, word for word (spec "Skill").
func TestAssets_SkillsMatchTheSpec(t *testing.T) {
	cases := map[string]string{
		"handoff":        "---\nname: handoff\ndescription: Writes HANDOFF.md at the repository root with the goal, allowed files, decisions, progress, verification evidence and open risks. Use when ending or pausing a session, or when handing a task to another session or agent.\ndisable-model-invocation: true\n---\n",
		"commit-message": "---\nname: commit-message\ndescription: Writes a commit message for the staged changes in the repository's own commit convention, or Conventional Commits when it has none, and commits after confirmation.\ndisable-model-invocation: true\n---\n",
	}
	for name, front := range cases {
		data, err := fs.ReadFile(Plugins(), "squadrn-core/skills/"+name+"/SKILL.md")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(string(data), front) {
			t.Errorf("%s: frontmatter differs from the spec:\n%s", name, data)
		}
	}
}

// The handoff template has exactly six sections and fits in 60 lines.
func TestAssets_HandoffTemplateHasSixSections(t *testing.T) {
	data, err := fs.ReadFile(Plugins(), "squadrn-core/skills/handoff/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(data), "\n"); n > 60 {
		t.Errorf("SKILL.md has %d lines, more than 60", n)
	}
	if n := strings.Count(string(data), "\n## "); n != 6 {
		t.Errorf("template has %d sections, want 6", n)
	}
}

// commit-message carries three input and output examples.
func TestAssets_CommitMessageHasThreeExamples(t *testing.T) {
	data, err := fs.ReadFile(Plugins(), "squadrn-core/skills/commit-message/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"fix(auth): reject expired refresh tokens", "docs(readme): document shim installation on macOS", "git diff --staged", "git commit -F -"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("SKILL.md lacks %q", want)
		}
	}
	if n := strings.Count(string(data), "\nInput:"); n != 3 {
		t.Errorf("SKILL.md has %d examples, want 3", n)
	}
}
