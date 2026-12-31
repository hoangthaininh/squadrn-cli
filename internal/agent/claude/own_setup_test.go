package claude

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

func ownHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	for _, path := range []string{"skills/mine/SKILL.md", "agents/rev.md", "agents/Explore.md", "agents/.DS_Store", "CLAUDE.md", ".claude.json"} {
		path = filepath.Join(home, ".claude", path)
		if strings.HasSuffix(path, ".claude.json") {
			path = filepath.Join(home, ".claude.json")
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(home, ".claude", "commands"), 0o700); err != nil {
		t.Fatal(err)
	}
	return home
}

func TestOwnSetup_NamesWhatIsThere(t *testing.T) {
	if got := OwnSetup(ownHome(t)); !slices.Equal(got, []string{"agents", "skills", "CLAUDE.md"}) {
		t.Errorf("OwnSetup = %v", got)
	}
	if got := OwnSetup(t.TempDir()); got != nil {
		t.Errorf("OwnSetup of an empty home = %v", got)
	}
}

// Only an account that asks for it gets the links, and only it reads the user's instructions.
func TestPlan_OwnSetup(t *testing.T) {
	home := ownHome(t)
	c := New(agent.Homes{Dirs: xdg.Dirs{Data: "/data"}}, "1.0.0", agent.Host{Home: home, Binary: "/bin/squadrn"})
	mine := profile.Account{Name: "mine", Agent: profile.AgentClaude, OwnSetup: true}
	client := profile.Account{Name: "client", Agent: profile.AgentClaude}
	p := profile.Profile{
		Accounts: map[string]profile.Account{"mine": mine, "client": client},
		Workspaces: map[string]profile.Workspace{
			"own":   {Name: "own", Pools: map[profile.Agent][]string{profile.AgentClaude: {"mine"}}},
			"work":  {Name: "work", Pools: map[profile.Agent][]string{profile.AgentClaude: {"client"}}},
			"mixed": {Name: "mixed", Pools: map[profile.Agent][]string{profile.AgentClaude: {"client", "mine"}}},
		},
	}
	links, excluded := map[string]string{}, map[string]bool{}
	for _, a := range []profile.Account{mine, client} {
		for _, ch := range c.Plan(a, p) {
			rel, err := filepath.Rel(c.homes.Dir(a), ch.Path)
			if err == nil && ch.Symlink != "" && rel != "ide" {
				links[a.Name+"/"+rel] = strings.TrimPrefix(ch.Symlink, home+"/.claude/")
			}
			if strings.Contains(ch.JSONKey+string(ch.Content), "CLAUDE.md") {
				excluded[a.Name+" "+filepath.Base(filepath.Dir(ch.Path))] = true
			}
		}
	}
	want := map[string]string{"mine/skills": "skills", "mine/commands": "commands", "mine/CLAUDE.md": "CLAUDE.md", "mine/agents/rev.md": "agents/rev.md"}
	if len(links) != len(want) {
		t.Errorf("links = %v, want %v", links, want)
	}
	for k, v := range want {
		if links[k] != v {
			t.Errorf("link %s to %q, want %q", k, links[k], v)
		}
	}
	if len(excluded) != 2 || !excluded["client client"] || !excluded["client work"] {
		t.Errorf("CLAUDE.md is excluded in %v, want the client's account and workspace only", excluded)
	}
}

func TestLaunchArgs_OwnMcp(t *testing.T) {
	home := ownHome(t)
	w := profile.Workspace{Name: "own"}
	args := func(home string, a profile.Account) string {
		return strings.Join(New(agent.Homes{Dirs: xdg.Dirs{Data: "/data"}}, "1.0.0", agent.Host{Home: home}).LaunchArgs(a, w), " ")
	}
	const settings = "--settings /data/workspaces/own/settings.json"
	if got := args(home, profile.Account{OwnMcp: true}); got != "--mcp-config="+home+"/.claude.json "+settings {
		t.Errorf("args = %s", got)
	}
	if got := args(home, profile.Account{OwnSetup: true}); got != settings {
		t.Errorf("without own_mcp: %s", got)
	}
	if got := args(t.TempDir(), profile.Account{OwnMcp: true}); got != settings {
		t.Errorf("without the file: %s", got)
	}
}
