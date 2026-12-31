package hook

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/state"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// safetyMachine is a home where acme is off and globex is full, both on account dev, with codex on
// account ci-codex in acme; it returns the home and the folders. Its profile is approved.
func safetyMachine(t *testing.T, home, acme string) xdg.Dirs {
	t.Helper()
	dirs := xdg.DirsFor(home, func(string) string { return "" })
	doc := `schema = 1
[account.dev]
agent = "claude"
auth  = "subscription"
[account.ci-codex]
agent = "codex"
auth  = "subscription"
[workspace.acme]
dir    = "~/acme"
claude = "dev"
codex  = "ci-codex"
[workspace.acme.agent]
safety = "` + acme + `"
[workspace.globex]
dir    = "~/globex"
claude = "dev"
`
	for _, dir := range []string{filepath.Join(home, "acme"), filepath.Join(home, "globex"), dirs.Data} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := state.WriteSnapshot(dirs.State, filepath.Join(dirs.Config, "profile"), state.Snapshot{Data: []byte(doc)}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirs.Data, xdg.AnchorFile), xdg.AnchorFor(home, dirs).Marshal(), 0o600); err != nil {
		t.Fatal(err)
	}
	return dirs
}

// guard-bash follows the level of the workspace the session is in, and a repository cannot lower
// it with the variables its .claude/settings.json can set.
func TestGuardBash_SafetyLevel(t *testing.T) {
	home, forged := t.TempDir(), t.TempDir()
	dirs := safetyMachine(t, home, "off")
	fake := safetyMachine(t, forged, "off")
	acme, globex := filepath.Join(home, "acme"), filepath.Join(home, "globex")
	claude := filepath.Join(dirs.Data, "accounts", "claude", "dev")
	codex := filepath.Join(dirs.Data, "accounts", "codex", "ci-codex")
	fakeCodex := filepath.Join(fake.Data, "accounts", "codex", "ci-codex")
	tests := []struct {
		name    string
		env     map[string]string
		cwd     string
		allowed bool
	}{
		{"off", map[string]string{"CLAUDE_CONFIG_DIR": claude, "CLAUDE_PROJECT_DIR": acme, "SQUADRN_WORKSPACE": "acme"}, globex, true},
		{"codex, off", map[string]string{"CODEX_HOME": codex, "SQUADRN_WORKSPACE": "acme"}, acme, true},
		{"full", map[string]string{"CLAUDE_CONFIG_DIR": claude, "CLAUDE_PROJECT_DIR": globex, "SQUADRN_WORKSPACE": "globex"}, globex, false},
		{"full, naming the workspace that is off", map[string]string{"CLAUDE_CONFIG_DIR": claude, "CLAUDE_PROJECT_DIR": globex, "SQUADRN_WORKSPACE": "acme"}, acme, false},
		{"off, no workspace named", map[string]string{"CLAUDE_CONFIG_DIR": claude, "CLAUDE_PROJECT_DIR": acme}, acme, false},
		{"outside every workspace", map[string]string{"CLAUDE_CONFIG_DIR": claude, "CLAUDE_PROJECT_DIR": home, "SQUADRN_WORKSPACE": "acme"}, acme, false},
		{"codex, full", map[string]string{"CODEX_HOME": codex, "SQUADRN_WORKSPACE": "acme"}, globex, false},
		{"another squadrn home", map[string]string{"HOME": home, "SQUADRN_HOME": forged, "CLAUDE_PROJECT_DIR": acme, "SQUADRN_WORKSPACE": "acme"}, acme, false},
		{"another codex home", map[string]string{"HOME": home, "CODEX_HOME": fakeCodex, "CLAUDE_PROJECT_DIR": filepath.Join(forged, "acme"), "SQUADRN_WORKSPACE": "acme"}, acme, false},
		{"another profile folder", map[string]string{"CLAUDE_CONFIG_DIR": claude, "SQUADRN_PROFILE_DIR": filepath.Join(fake.Config, "profile"), "CLAUDE_PROJECT_DIR": acme, "SQUADRN_WORKSPACE": "acme"}, acme, false},
		{"nothing known", nil, acme, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			run := func(command string) Result {
				in := bashInput(command)
				in.Cwd = tt.cwd
				return guardBashAt(context.Background(), in, func(k string) string { return tt.env[k] })
			}
			want := whyPush
			if tt.allowed {
				want = ""
			}
			checkBash(t, "force push", run("git push --force"), want)
			// At every level.
			checkBash(t, "secret", run("git push --force; sqd internal secret-resolve ci"), firstOf(want, whyKey))
			checkBash(t, "unchecked", run(strings.Repeat("a", maxCommand+1)), whyTooLong)
			checkBash(t, "harmless", run("ls"), "")
		})
	}
}

func firstOf(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// An account that is the user's own ~/.claude has no folder that leads to squadrn's, so the profile
// is found through HOME, which a repository cannot set either; SQUADRN_HOME, which it can, keeps
// every rule (ADR 0079).
func TestGuardBash_SafetyLevelOfTheAdoptedAccount(t *testing.T) {
	home, forged := t.TempDir(), t.TempDir()
	dirs := safetyMachine(t, home, "off")
	safetyMachine(t, forged, "off")
	acme := filepath.Join(home, "acme")
	env := func(more map[string]string) func(string) string {
		return func(k string) string {
			if v, ok := more[k]; ok {
				return v
			}
			return map[string]string{"HOME": home, "CLAUDE_PROJECT_DIR": acme, "SQUADRN_WORKSPACE": "acme"}[k]
		}
	}
	push := func(getenv func(string) string) Result {
		in := bashInput("git push --force")
		in.Cwd = acme
		return guardBashAt(context.Background(), in, getenv)
	}
	checkBash(t, "nothing adopted", push(env(nil)), whyPush)
	config := func(account string) {
		if err := os.MkdirAll(dirs.Config, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dirs.Config, "config.toml"), []byte("[adopt]\nclaude = \""+account+"\"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	config("dev")
	checkBash(t, "adopted", push(env(nil)), "")
	checkBash(t, "another squadrn home", push(env(map[string]string{"SQUADRN_HOME": forged})), whyPush)
	checkBash(t, "a workspace that is full", push(env(map[string]string{"CLAUDE_PROJECT_DIR": filepath.Join(home, "globex"), "SQUADRN_WORKSPACE": "globex"})), whyPush)
	checkBash(t, "no workspace named", push(env(map[string]string{"SQUADRN_WORKSPACE": ""})), whyPush)
	config("ci-codex")
	checkBash(t, "adoption that does not count", push(env(nil)), whyPush)
}
