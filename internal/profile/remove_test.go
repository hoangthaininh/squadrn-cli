package profile

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

const removeBase = `#:schema https://example.com/squadrn.schema.json
schema = 1

# ---- Accounts ----

# paid by Acme
[account.acme-claude]
agent = "claude"
auth  = "subscription"

[account.home-claude]
agent = "claude"
auth  = "subscription"

# ---- Workspaces ----

[workspace.acme]
dir    = "~/work/acme"  # the client
claude = "acme-claude"
# codex = "acme-codex"

[workspace.acme.agent]
allow = [
  "Bash(make:*)",
  # keep this one
  "Bash(go vet:*)",
]

# [workspace.acme.gate]
# command = "go vet ./..."

# ---- Mine ----

# my own things
[workspace.home]
dir    = "~/code"
claude = "home-claude"
`

func planRemoval(t *testing.T, content string, tables [][]string, expect func(*Profile)) (Removal, error) {
	t.Helper()
	home := t.TempDir()
	path := filepath.Join(home, "squadrn.toml")
	if err := os.WriteFile(path, []byte(content), 0o640); err != nil { //nolint:gosec // G306: a mode Write must keep
		t.Fatal(err)
	}
	return PlanRemoval(path, tables, expect, func(name string) string {
		if name == "HOME" {
			return home
		}
		return ""
	})
}

func workspaceGone(name string) ([][]string, func(*Profile)) {
	return [][]string{{"workspace", name}}, func(p *Profile) { delete(p.Workspaces, name) }
}

func TestPlanRemoval_KeepsEverythingElse(t *testing.T) {
	cut := func(s string, parts ...string) string {
		for _, p := range parts {
			if strings.Count(s, p) != 1 {
				t.Fatalf("%q is %d times in the sample", p, strings.Count(s, p))
			}
			s = strings.Replace(s, p, "", 1)
		}
		return s
	}
	_, acme, _ := strings.Cut(removeBase, "# ---- Workspaces ----\n\n")
	acme, _, _ = strings.Cut(acme, "# ---- Mine")
	_, home, _ := strings.Cut(removeBase, "# ---- Mine ----\n")
	split := "schema = 1\n[account.a1]\nagent = \"claude\"\nauth = \"subscription\"\n[workspace.acme]\ndir = \"~/a\"\nclaude = \"a1\"\n# of home\n[workspace.home]\ndir = \"~/b\"\nclaude = \"a1\"\n[workspace.acme.gate]\ncommand = '''\n[workspace.home]\n# not a comment'''\n"
	const two = "schema = 1\n[account.a1]\nagent = \"claude\"\nauth = \"subscription\"\n"
	for _, tt := range []struct{ name, in, remove, want string }{
		{"a table with all that is its own", removeBase, "acme", cut(removeBase, acme)},
		{"the last table", removeBase, "home", cut(removeBase, home)},
		{"tables apart, and brackets in a string", split, "acme", "schema = 1\n[account.a1]\nagent = \"claude\"\nauth = \"subscription\"\n# of home\n[workspace.home]\ndir = \"~/b\"\nclaude = \"a1\"\n"},
		{
			"commented tables next to other comments",
			two + "[workspace.acme]\ndir = \"~/a\"\nclaude = \"a1\"\n# [workspace.later]\n# dir = \"~/c\"\n\n# Mine\n# [workspace.acme.gate]\n# command = \"go vet\"\n",
			"acme", two + "# [workspace.later]\n# dir = \"~/c\"\n\n# Mine\n",
		},
		{"a quoted name and CRLF", "schema = 1\r\n\r\n[account.a1]\r\nagent = \"claude\"\r\nauth = \"subscription\"\r\n\r\n[ workspace . \"acme\" ]\r\ndir = \"~/a\"\r\nclaude = \"a1\"\r\n", "acme", "schema = 1\r\n\r\n[account.a1]\r\nagent = \"claude\"\r\nauth = \"subscription\"\r\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tables, expect := workspaceGone(tt.remove)
			r, err := planRemoval(t, tt.in, tables, expect)
			if err != nil {
				t.Fatal(err)
			}
			if string(r.New) != tt.want {
				t.Errorf("left:\n%s\nwant:\n%s", r.New, tt.want)
			}
			if err := r.Write(); err != nil {
				t.Fatal(err)
			}
			got, _ := os.ReadFile(r.path)
			if fi, _ := os.Stat(r.path); string(got) != tt.want || fi.Mode().Perm() != 0o640 {
				t.Errorf("written %q, mode %v", got, fi.Mode())
			}
		})
	}
}

// What AppendTable adds, a removal takes back, byte for byte.
func TestPlanRemoval_UndoesAppendTable(t *testing.T) {
	const table = "[workspace.new]\ndir    = \"~/new\"\nclaude = \"home-claude\"\n\n[workspace.new.agent]\ntoolchains = [\"go\"]\n\n# [workspace.new.gate]\n# command = \"go vet ./...\"\n"
	tables, expect := workspaceGone("new")
	r, err := planRemoval(t, string(appended([]byte(removeBase), table)), tables, expect)
	if err != nil || string(r.New) != removeBase {
		t.Errorf("err %v, left:\n%s", err, r.New)
	}
}

func TestPlanRemoval_RefusesFormsItDoesNotKnow(t *testing.T) {
	const account = "schema = 1\n[account.a1]\nagent = \"claude\"\nauth = \"subscription\"\n"
	for name, in := range map[string]string{
		"inline table":  account + "[workspace]\nacme = {dir = \"~/a\", claude = \"a1\"}\nhome = {dir = \"~/b\", claude = \"a1\"}\n",
		"dotted keys":   account + "[workspace]\nacme.dir = \"~/a\"\nacme.claude = \"a1\"\n",
		"partly inline": account + "[workspace.acme]\ndir = \"~/a\"\nclaude = \"a1\"\n[workspace]\nhome = {dir = \"~/b\", claude = \"a1\"}\nacme2 = {dir = \"~/c\", claude = \"a1\"}\n",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := parse([]byte(in), "/home/you", nil); err != nil {
				t.Fatalf("the sample is not a valid profile: %v", err)
			}
			remove := "acme"
			if name == "partly inline" {
				remove = "home"
			}
			tables, expect := workspaceGone(remove)
			_, err := planRemoval(t, in, tables, expect)
			var e *msg.Error
			if !errors.As(err, &e) || e.Code != "profile.not_removable" {
				t.Errorf("err = %v, want profile.not_removable", err)
			}
		})
	}
}

func TestRemoval_WriteKeepsALaterSave(t *testing.T) {
	tables, expect := workspaceGone("acme")
	r, err := planRemoval(t, removeBase, tables, expect)
	if err != nil {
		t.Fatal(err)
	}
	saved := removeBase + "# saved meanwhile\n"
	if err := os.WriteFile(r.path, []byte(saved), 0o600); err != nil {
		t.Fatal(err)
	}
	var e *msg.Error
	if err := r.Write(); !errors.As(err, &e) || e.Code != "state.file_changed" {
		t.Errorf("Write = %v, want state.file_changed", err)
	}
	if got, _ := os.ReadFile(r.path); string(got) != saved {
		t.Errorf("the save was lost: %s", got)
	}
}

func TestHasDefaultTier(t *testing.T) {
	base := "schema = 1\n\n" + TierTable("max")
	for name, tt := range map[string]struct {
		data string
		want bool
	}{
		"as written": {base, true},
		"edited":     {strings.Replace(base, "opus", "fable", 1), false},
		"none":       {"schema = 1\n", false},
		"a comment":  {strings.Replace(base, "[tier", "# ours\n[tier", 1), false},
	} {
		if got := HasDefaultTier([]byte(tt.data), "max"); got != tt.want {
			t.Errorf("%s: HasDefaultTier = %v", name, got)
		}
	}
}

// Whatever valid profile it is given, a removal either refuses or leaves exactly the rest.
func FuzzPlanRemoval(f *testing.F) {
	f.Add([]byte(removeBase))
	f.Add([]byte("schema = 1\n[account.a1]\nagent = \"claude\"\nauth = \"subscription\"\n[workspace.acme]\ndir = \"~/a\"\nclaude = \"a1\"\n[workspace.acme.gate]\ncommand = '''\n[workspace.home]\n#'''\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		old, err := parse(data, "/home/you", nil)
		if err != nil {
			t.Skip()
		}
		for name := range old.Workspaces {
			out := without(data, [][]string{{"workspace", name}})
			if len(out) > len(data) {
				t.Fatalf("grew: %q", out)
			}
			_, _ = parse(out, "/home/you", nil) // may fail, and PlanRemoval then refuses; never panics
		}
	})
}
