package profile

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// loadIn parses src with a real temporary home, so canonical paths resolve on disk.
func loadIn(t *testing.T, src string) (*Profile, string) {
	t.Helper()
	home := t.TempDir()
	p, err := parse([]byte("schema = 1\n"+src), home)
	if err != nil {
		t.Fatalf("parse: %v\n%+v", err, problemsOf(err))
	}
	return p, home
}

func mkdir(t *testing.T, parts ...string) string {
	t.Helper()
	dir := filepath.Join(parts...)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	return dir
}

const nested = `[workspace.code]
dir = "~/code"
[workspace.globex]
dir = "~/code/globex"
[workspace.acme]
dir = "~/work/acme"
[workspace.acme-old]
dir = "~/work/acme-old"
`

func TestWorkspaceFor_LongestPrefixWins(t *testing.T) {
	p, home := loadIn(t, nested)
	mkdir(t, home, "code", "globex", "api")
	mkdir(t, home, "code", "other")
	mkdir(t, home, "work", "acme-old", "src")
	mkdir(t, home, "work", "acme", "src")

	tests := []struct {
		dir  string
		want string // empty: outside every workspace
	}{
		{"code", "code"},
		{"code/other", "code"},
		{"code/globex", "globex"},
		{"code/globex/api", "globex"},
		{"code/globex/api/not-yet-created", "globex"},
		{"work/acme/src", "acme"},
		{"work/acme-old/src", "acme-old"}, // a sibling sharing a prefix is not inside acme
		{"work", ""},
		{".", ""},
	}
	for _, tt := range tests {
		t.Run(tt.dir, func(t *testing.T) {
			w, ok := p.WorkspaceFor(filepath.Join(home, tt.dir))
			if got := name(w, ok); got != tt.want {
				t.Fatalf("WorkspaceFor(%s) = %q, want %q", tt.dir, got, tt.want)
			}
		})
	}
}

// INV-2: the owner of a directory does not depend on the order of the tables.
func TestWorkspaceFor_IndependentOfTableOrder(t *testing.T) {
	tables := strings.SplitAfter(nested, "\"\n")
	tables = tables[:len(tables)-1]
	r := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // a fixed seed keeps failures reproducible
	for i := range 20 {
		r.Shuffle(len(tables), func(a, b int) { tables[a], tables[b] = tables[b], tables[a] })
		p, home := loadIn(t, strings.Join(tables, ""))
		for dir, want := range map[string]string{
			"code/globex/x": "globex", "code/x": "code", "work/acme/x": "acme", "work/acme-old": "acme-old",
		} {
			w, ok := p.WorkspaceFor(filepath.Join(home, dir))
			if got := name(w, ok); got != want {
				t.Fatalf("order %d %v: WorkspaceFor(%s) = %q, want %q", i, tables, dir, got, want)
			}
		}
	}
}

// A workspace reached through a symlink is the workspace of its real directory, and a link
// into a workspace belongs to it.
func TestWorkspaceFor_FollowsSymlinks(t *testing.T) {
	p, home := loadIn(t, nested)
	target := mkdir(t, home, "code", "globex")
	link := filepath.Join(home, "globex-link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}

	w, ok := p.WorkspaceFor(filepath.Join(link, "sub"))
	if got := name(w, ok); got != "globex" {
		t.Fatalf("WorkspaceFor(link/sub) = %q, want globex", got)
	}
}

func TestWorkspaceFor_FoldsCaseOnDarwin(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("case folding applies on darwin only")
	}
	p, home := loadIn(t, nested)
	mkdir(t, home, "code", "globex")

	w, ok := p.WorkspaceFor(filepath.Join(home, "Code", "GLOBEX"))
	if got := name(w, ok); got != "globex" {
		t.Fatalf("WorkspaceFor(Code/GLOBEX) = %q, want globex", got)
	}
}

func TestWorkspaceFor_NoWorkspaces(t *testing.T) {
	p, home := loadIn(t, "")
	if _, ok := p.WorkspaceFor(home); ok {
		t.Fatal("found a workspace in an empty profile")
	}
}

// A Profile built in code, as other packages' tests do, matches like one from Load.
func TestWorkspaceFor_ProfileNotFromLoad(t *testing.T) {
	root := t.TempDir()
	p := &Profile{Workspaces: map[string]Workspace{
		"acme":    {Name: "acme", Dir: filepath.Join(root, "acme")},
		"nowhere": {Name: "nowhere"},
	}}

	w, ok := p.WorkspaceFor(filepath.Join(root, "acme", "api"))
	if got := name(w, ok); got != "acme" {
		t.Fatalf("WorkspaceFor = %q, want acme", got)
	}
}

func TestModel(t *testing.T) {
	p, err := Load(filepath.Join("testdata", "sample.toml"), home)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		account Account
		tier    Tier
		want    string
		ok      bool
	}{
		{Account{Agent: AgentClaude, Plan: "max"}, TierDeep, "best", true},
		{Account{Agent: AgentClaude, Plan: "pro"}, TierDeep, "sonnet", true},
		{Account{Agent: AgentClaude, Plan: "api"}, TierFast, "haiku", true},
		{Account{Agent: AgentClaude, Plan: "enterprise"}, TierFast, "", false}, // no table for enterprise
		{Account{Agent: AgentCodex}, TierBalanced, "gpt-6.2-sol", true},
		{Account{Agent: "other"}, TierFast, "", false},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%s-%s-%s", tt.account.Agent, tt.account.Plan, tt.tier), func(t *testing.T) {
			got, ok := p.Model(tt.account, tt.tier)
			if got != tt.want || ok != tt.ok {
				t.Fatalf("Model = %q, %v; want %q, %v", got, ok, tt.want, tt.ok)
			}
		})
	}
}

// name is the table name of w, or "" when no workspace was found.
func name(w Workspace, ok bool) string {
	if !ok {
		return ""
	}
	return w.Name
}
