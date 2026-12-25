package workspace

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

const accounts = `schema = 1
[account.acme-claude]
agent = "claude"
plan  = "max"
auth  = "subscription"
[account.acme-codex]
agent = "codex"
auth  = "subscription"
[account.home-claude]
agent = "claude"
plan  = "max"
auth  = "subscription"
[tier.claude.max]
fast = "haiku"
balanced = "sonnet"
deep = "opus"
[tier.codex]
fast = "gpt-6-luna"
balanced = "gpt-6.2-sol"
deep = "gpt-6.2-sol"
`

func load(t *testing.T, home, body string) Machine {
	t.Helper()
	path := filepath.Join(t.TempDir(), ProfileFile)
	if err := os.WriteFile(path, []byte(accounts+body), 0o600); err != nil {
		t.Fatal(err)
	}
	p, err := profile.Load(path, home)
	if err != nil {
		var ve *profile.ValidationError
		if errors.As(err, &ve) {
			t.Fatalf("%v: %+v", err, ve.Problems)
		}
		t.Fatal(err)
	}
	return Machine{Profile: p, Dirs: xdg.Dirs{Config: "/c", Data: filepath.Join(home, "data"), State: "/s"}, Version: "1.0.0"}
}

func mkdir(t *testing.T, path string) string {
	t.Helper()
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	mkdir(t, filepath.Dir(path))
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestProfilePath_Precedence(t *testing.T) {
	home := t.TempDir()
	dirs := xdg.Dirs{Config: filepath.Join(home, "cfg")}
	env := map[string]string{}
	getenv := func(k string) string { return env[k] }

	if got, err := ProfilePath(dirs, home, getenv); err != nil || got != filepath.Join(home, "cfg", "profile", ProfileFile) {
		t.Errorf("default = %q, %v", got, err)
	}
	writeFile(t, filepath.Join(dirs.Config, "config.toml"), `profile_dir = "~/shared"`)
	if got, _ := ProfilePath(dirs, home, getenv); got != filepath.Join(home, "shared", ProfileFile) {
		t.Errorf("config.toml = %q", got)
	}
	env["SQUADRN_PROFILE_DIR"] = "relative" // ignored, like a relative SQUADRN_HOME
	if got, _ := ProfilePath(dirs, home, getenv); got != filepath.Join(home, "shared", ProfileFile) {
		t.Errorf("relative SQUADRN_PROFILE_DIR = %q", got)
	}
	env["SQUADRN_PROFILE_DIR"] = "~/override/"
	if got, _ := ProfilePath(dirs, home, getenv); got != filepath.Join(home, "override", ProfileFile) {
		t.Errorf("SQUADRN_PROFILE_DIR = %q", got)
	}
	delete(env, "SQUADRN_PROFILE_DIR")
	writeFile(t, filepath.Join(dirs.Config, "config.toml"), `profile_dir = 1`)
	var e *msg.Error
	if _, err := ProfilePath(dirs, home, getenv); !errors.As(err, &e) || e.Code != "config.invalid" {
		t.Errorf("bad config.toml = %v", err)
	}
}

func TestResolve_NestedMostSpecificWins(t *testing.T) {
	home := t.TempDir()
	m := load(t, home, `
[workspace.code]
dir = "~/code"
claude = "home-claude"
[workspace.acme]
dir = "~/code/acme"
claude = "acme-claude"
`)
	mkdir(t, filepath.Join(home, "code", "acme", "src"))
	for dir, want := range map[string]string{
		filepath.Join(home, "code", "acme", "src"): "acme",
		filepath.Join(home, "code", "other"):       "code",
		filepath.Join(home, "code", "acme-old"):    "code",
	} {
		if ws, ok := m.Resolve(dir); !ok || ws.Name != want {
			t.Errorf("Resolve(%s) = %q, %v; want %q", dir, ws.Name, ok, want)
		}
	}
	if _, ok := m.Resolve(home); ok {
		t.Error("home resolved to a workspace")
	}
}

// INV-2: shuffling and nesting the tables never changes which workspace a directory gets.
func TestResolve_INV2_OrderIndependent(t *testing.T) {
	home := t.TempDir()
	seed := rand.Uint64() //nolint:gosec // a logged seed makes failures reproducible
	t.Logf("seed %d", seed)
	r := rand.New(rand.NewPCG(seed, 0)) //nolint:gosec // seeded, so failures reproduce
	names := []string{"aa", "bb", "cc", "dd", "ee", "ff"}
	dirs := []string{"~/w", "~/w/x", "~/w/x/y", "~/v", "~/w/xy", "~/w/x/y/z"}
	var first map[string]string
	for range 20 {
		r.Shuffle(len(names), func(i, j int) { names[i], names[j] = names[j], names[i] })
		var b strings.Builder
		for i, n := range names {
			fmt.Fprintf(&b, "[workspace.%s]\ndir = %q\nclaude = \"acme-claude\"\n", n, dirs[i])
		}
		m := load(t, home, b.String())
		got := map[string]string{}
		for _, d := range []string{"w/x/y/z/q", "w/xy", "w/x/yy", "v", "w", "u"} {
			ws, _ := m.Resolve(filepath.Join(home, d))
			got[d] = ws.Dir // the directory, since names move between tables
		}
		if first == nil {
			first = got
		} else if fmt.Sprint(got) != fmt.Sprint(first) {
			t.Fatalf("resolution changed with table order:\n%v\n%v", got, first)
		}
	}
}

// git worktree add puts a .git file at the worktree root: "gitdir: <repo>/.git/worktrees/<n>",
// and that directory has a commondir file pointing at <repo>/.git and a gitdir file naming
// the worktree's .git file back. With relative paths both links are relative.
func makeWorktree(t *testing.T, repo, tree string, relative bool) {
	t.Helper()
	gitdir := filepath.Join(repo, ".git", "worktrees", "feature")
	writeFile(t, filepath.Join(gitdir, "commondir"), "../..\n")
	target, back := gitdir, filepath.Join(tree, ".git")
	if relative {
		target, back = rel(t, tree, gitdir), rel(t, gitdir, back)
	}
	writeFile(t, filepath.Join(tree, ".git"), "gitdir: "+target+"\n")
	writeFile(t, filepath.Join(gitdir, "gitdir"), back+"\n")
}

func rel(t *testing.T, base, target string) string {
	t.Helper()
	r, err := filepath.Rel(base, target)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestResolve_ExternalWorktreeUsesItsRepository(t *testing.T) {
	home := t.TempDir()
	m := load(t, home, `
[workspace.acme]
dir = "~/work/acme"
claude = "acme-claude"
`)
	repo := filepath.Join(home, "work", "acme", "api")
	for _, relative := range []bool{false, true} {
		tree := filepath.Join(home, ".worktrees", fmt.Sprint(relative), "api-feature")
		makeWorktree(t, repo, tree, relative)
		mkdir(t, filepath.Join(tree, "src"))

		if ws, ok := m.Resolve(filepath.Join(tree, "src")); !ok || ws.Name != "acme" {
			t.Errorf("relative=%v: Resolve(worktree) = %q, %v", relative, ws.Name, ok)
		}
	}
}

func TestMainRepo_IgnoresWhatIsNotAWorktree(t *testing.T) {
	root := t.TempDir()
	// A submodule: a .git file whose git directory has no commondir.
	writeFile(t, filepath.Join(root, "super", ".git", "modules", "lib", "HEAD"), "ref: x\n")
	writeFile(t, filepath.Join(root, "super", "lib", ".git"), "gitdir: ../.git/modules/lib\n")
	// A normal checkout with a .git directory.
	mkdir(t, filepath.Join(root, "plain", ".git"))
	// A worktree of a bare repository: commondir does not end in .git.
	writeFile(t, filepath.Join(root, "bare.git", "worktrees", "w", "commondir"), "../..\n")
	writeFile(t, filepath.Join(root, "bare-tree", ".git"), "gitdir: "+filepath.Join(root, "bare.git", "worktrees", "w")+"\n")
	// A forged .git file naming a real repository's commondir: no worktrees folder entry
	// names it back.
	writeFile(t, filepath.Join(root, "forged", ".git"), "gitdir: g\n")
	writeFile(t, filepath.Join(root, "forged", "g", "commondir"), "../../plain/.git\n")
	// A forged entry inside the worktrees folder that names another worktree.
	writeFile(t, filepath.Join(root, "plain", ".git", "worktrees", "x", "commondir"), "../..\n")
	writeFile(t, filepath.Join(root, "plain", ".git", "worktrees", "x", "gitdir"), filepath.Join(root, "other", ".git")+"\n")
	writeFile(t, filepath.Join(root, "other", ".git"), "x\n")
	writeFile(t, filepath.Join(root, "claimer", ".git"), "gitdir: "+filepath.Join(root, "plain", ".git", "worktrees", "x")+"\n")
	// Broken .git files.
	writeFile(t, filepath.Join(root, "junk", ".git"), "not a gitdir line\n")
	writeFile(t, filepath.Join(root, "nocommon", ".git"), "gitdir: /nonexistent/x\n")

	for _, d := range []string{"super/lib", "plain", "bare-tree", "forged", "claimer", "junk", "nocommon", "."} {
		if repo, ok := MainRepo(filepath.Join(root, d)); ok {
			t.Errorf("MainRepo(%s) = %q, want none", d, repo)
		}
	}
}

func TestEnv_CoversEveryAgentOfTheWorkspace(t *testing.T) {
	home := t.TempDir()
	m := load(t, home, `
[workspace.acme]
dir = "~/acme"
claude = "acme-claude"
codex = "acme-codex"
[workspace.solo]
dir = "~/solo"
codex = "acme-codex"
`)
	names := func(ws string) []string {
		var out []string
		for _, v := range m.Env(m.Profile.Workspaces[ws]) {
			if v.Value != nil {
				out = append(out, v.Name+"="+*v.Value)
			}
		}
		return out
	}
	acme := names("acme")
	for _, want := range []string{"SQUADRN_WORKSPACE=acme", "CLAUDE_CONFIG_DIR=" + filepath.Join(home, "data", "accounts", "claude", "acme-claude"), "CODEX_HOME=" + filepath.Join(home, "data", "accounts", "codex", "acme-codex")} {
		if !slices.Contains(acme, want) {
			t.Errorf("acme env misses %s: %v", want, acme)
		}
	}
	for _, v := range names("solo") {
		if strings.HasPrefix(v, "CLAUDE_CONFIG_DIR=") {
			t.Errorf("solo allows no Claude account but sets %s", v)
		}
	}
	// A parent session's Claude account must not reach an agent started in solo.
	var unset []string
	for _, v := range m.Env(m.Profile.Workspaces["solo"]) {
		if v.Value == nil {
			unset = append(unset, v.Name)
		}
	}
	for _, want := range []string{"CLAUDE_CONFIG_DIR", "ANTHROPIC_CONFIG_DIR", "CLAUDE_CODE_PLUGIN_DIRS"} {
		if !slices.Contains(unset, want) {
			t.Errorf("solo does not unset %s: %v", want, unset)
		}
	}
	unnamed := m.Env(profile.Workspace{Pools: map[profile.Agent][]string{profile.AgentClaude: {"acme-claude"}}})
	if unnamed[0].Name != "SQUADRN_WORKSPACE" || unnamed[0].Value != nil {
		t.Errorf("a workspace without a name sets SQUADRN_WORKSPACE: %+v", unnamed[0])
	}
}

func TestLaunchArgs_PerAgent(t *testing.T) {
	home := t.TempDir()
	m := load(t, home, `
[workspace.acme]
dir = "~/acme"
claude = "acme-claude"
codex = "acme-codex"
[workspace.acme.agent]
tier = "fast"
[workspace.solo]
dir = "~/solo"
codex = "acme-codex"
`)
	acme := m.Profile.Workspaces["acme"]
	if got := m.LaunchArgs(acme, profile.AgentClaude); !slices.Equal(got, []string{"--settings", agent.SettingsFile(m.Dirs, "acme")}) {
		t.Errorf("claude args = %q", got)
	}
	if got := m.LaunchArgs(acme, profile.AgentCodex); !slices.Equal(got, []string{"-c", `model="gpt-6-luna"`}) {
		t.Errorf("codex args = %q", got)
	}
	if got := m.LaunchArgs(m.Profile.Workspaces["solo"], profile.AgentClaude); got != nil {
		t.Errorf("args for an agent the workspace does not allow = %q", got)
	}
	if got := m.LaunchArgs(profile.Workspace{Pools: map[profile.Agent][]string{profile.AgentClaude: {"acme-claude"}}}, profile.AgentClaude); got != nil {
		t.Errorf("args without a workspace layer = %q", got)
	}
}

func TestCheckSynced_NeedsAccountDirAndSettings(t *testing.T) {
	home := t.TempDir()
	m := load(t, home, `
[workspace.acme]
dir = "~/acme"
claude = "acme-claude"
codex = "acme-codex"
`)
	ws := m.Profile.Workspaces["acme"]
	code := func(err error) string {
		var e *msg.Error
		if errors.As(err, &e) {
			return e.Code + " " + e.Args["path"]
		}
		return fmt.Sprint(err)
	}
	claudeDir := agent.AccountDir(m.Dirs, m.Profile.Accounts["acme-claude"])
	if got := code(m.CheckSynced(ws, profile.AgentClaude)); got != "workspace.not_synced "+claudeDir {
		t.Errorf("no account dir: %s", got)
	}
	mkdir(t, claudeDir)
	settings := agent.SettingsFile(m.Dirs, "acme")
	if got := code(m.CheckSynced(ws, profile.AgentClaude)); got != "workspace.not_synced "+settings {
		t.Errorf("no settings file: %s", got)
	}
	writeFile(t, settings, "{}")
	if err := m.CheckSynced(ws, profile.AgentClaude); err != nil {
		t.Errorf("synced claude: %v", err)
	}
	mkdir(t, agent.AccountDir(m.Dirs, m.Profile.Accounts["acme-codex"]))
	if err := m.CheckSynced(ws, profile.AgentCodex); err != nil {
		t.Errorf("synced codex needs no settings file: %v", err)
	}
	if err := m.CheckSynced(profile.Workspace{}, profile.AgentCodex); err != nil {
		t.Errorf("an agent without an account: %v", err)
	}
}

func TestMachine_AdaptersInFixedOrder(t *testing.T) {
	m := load(t, t.TempDir(), "")
	var names []string
	for _, a := range m.Adapters() {
		names = append(names, a.Name())
	}
	if !slices.Equal(names, []string{"claude", "codex"}) {
		t.Errorf("Adapters = %v, want claude then codex", names)
	}
}

// ADR 0037: Load reads the snapshot sync approved, never the profile folder as it is; one
// snapshot per folder, so another profile folder needs its own sync.
func TestLoad_ReadsOnlyTheApprovedSnapshot(t *testing.T) {
	home := t.TempDir()
	dirs := xdg.Dirs{Config: filepath.Join(home, "cfg"), State: filepath.Join(home, "state")}
	env := map[string]string{}
	getenv := func(k string) string { return env[k] }
	folder := filepath.Join(dirs.Config, "profile")
	code := func(err error) string {
		var e *msg.Error
		if errors.As(err, &e) {
			return e.Code
		}
		return fmt.Sprint(err)
	}

	if _, err := Load(dirs, home, getenv, ""); code(err) != "profile.not_found" {
		t.Errorf("no profile at all: %v", err)
	}
	writeFile(t, filepath.Join(folder, ProfileFile), "schema = 1\n")
	if _, err := Load(dirs, home, getenv, ""); code(err) != "profile.no_snapshot" {
		t.Errorf("profile without a snapshot: %v", err)
	}
	if err := state.WriteSnapshot(dirs.State, folder, state.Snapshot{Data: []byte(accounts), Commit: "abc"}); err != nil {
		t.Fatal(err)
	}
	m, err := Load(dirs, home, getenv, "")
	if err != nil || len(m.Profile.Accounts) == 0 {
		t.Fatalf("snapshot: %v", err)
	}
	if f, err := LoadFolder(dirs, home, getenv, ""); err != nil || len(f.Profile.Accounts) != 0 {
		t.Errorf("LoadFolder reads the folder: %v", err)
	}
	other := filepath.Join(home, "other")
	writeFile(t, filepath.Join(other, ProfileFile), accounts)
	env["SQUADRN_PROFILE_DIR"] = other
	if _, err := Load(dirs, home, getenv, ""); code(err) != "profile.no_snapshot" {
		t.Errorf("another profile folder uses the snapshot of the first: %v", err)
	}
}
