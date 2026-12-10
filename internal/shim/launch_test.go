package shim

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
)

func (f *fixture) launcher(dir string) (process, *execCall) {
	pr, call := f.process("", dir)
	return pr, call
}

// INV-10: a process in another workspace than the session's is refused, even when the two
// workspaces share one account; the session's own workspace and dirs outside are allowed.
func TestLaunch_INV10_ComparesWorkspaces(t *testing.T) {
	f := newFixture(t)
	f.env["SQUADRN_WORKSPACE"] = "acme"
	f.env["CLAUDE_CONFIG_DIR"] = agent.AccountDir(f.dirs, accountNamed("acme-claude"))
	tests := []struct {
		dir  string
		want string
	}{
		{"work/acme/api", ""},
		{"elsewhere", ""},
		{"work/acme-old", "launch.wrong_workspace"}, // same account, other workspace
		{"code/app", "launch.wrong_workspace"},
	}
	for _, tt := range tests {
		pr, call := f.launcher(tt.dir)
		err := pr.launch([]string{"/opt/claude/bin/claude", "--bg", "task"})
		if got := codeOrEmpty(err); got != tt.want {
			t.Errorf("%s: launch() = %v, want %q", tt.dir, err, tt.want)
		}
		if tt.want == "" && (call.path != "/opt/claude/bin/claude" || !slices.Equal(call.argv, []string{"/opt/claude/bin/claude", "--bg", "task"})) {
			t.Errorf("%s: exec %q %q, want the arguments unchanged", tt.dir, call.path, call.argv)
		}
	}
	// SQUADRN_WORKSPACE set to the folder's workspace does not vouch for another account.
	f.env["SQUADRN_WORKSPACE"] = "home"
	pr, _ := f.launcher("code/app")
	if got := codeOrEmpty(pr.launch([]string{"/bin/true"})); got != "launch.wrong_workspace" {
		t.Errorf("spoofed workspace: %q, want launch.wrong_workspace", got)
	}
}

func TestLaunch_INV10_MatchesByAccountWithoutWorkspaceEnv(t *testing.T) {
	f := newFixture(t)
	f.env["CLAUDE_CONFIG_DIR"] = agent.AccountDir(f.dirs, accountNamed("acme-claude")) + "/"
	for dir, want := range map[string]string{"work/acme": "", "work/acme-old": "", "code/app": "launch.wrong_workspace"} {
		pr, _ := f.launcher(dir)
		if got := codeOrEmpty(pr.launch([]string{"/bin/true"})); got != want {
			t.Errorf("%s: %q, want %q", dir, got, want)
		}
	}
	delete(f.env, "CLAUDE_CONFIG_DIR") // the default ~/.claude owns no workspace
	pr, _ := f.launcher("work/acme")
	err := pr.launch([]string{"/bin/true"})
	if codeOrEmpty(err) != "launch.wrong_workspace" || !strings.Contains(err.Error(), `this session runs for "~/.claude"`) {
		t.Errorf("default config dir: %v", err)
	}
}

// INV-8: Claude Code wraps every nested self-spawn, so the launcher may find itself first.
func TestLaunch_INV8_PeelsNestedLaunchers(t *testing.T) {
	f := newFixture(t)
	f.env["SQUADRN_WORKSPACE"] = "acme"
	f.env["CLAUDE_CONFIG_DIR"] = agent.AccountDir(f.dirs, accountNamed("acme-claude"))
	pr, call := f.launcher("work/acme")
	cmd := []string{f.self, "internal", "launch", f.self, "internal", "launch", "/opt/claude", "-x"}

	if err := pr.launch(cmd); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(call.argv, []string{"/opt/claude", "-x"}) {
		t.Fatalf("argv = %q", call.argv)
	}
	if got := peel([]string{"/other/bin", "internal", "launch", "x"}, f.self); len(got) != 4 {
		t.Fatalf("peel removed a program that is not squadrn: %q", got)
	}
}

func TestLaunch_BareNameAndErrors(t *testing.T) {
	f := newFixture(t)
	f.env["SQUADRN_WORKSPACE"] = "acme"
	f.env["CLAUDE_CONFIG_DIR"] = agent.AccountDir(f.dirs, accountNamed("acme-claude"))
	pr, call := f.launcher("work/acme")
	if err := pr.launch([]string{"sh", "-c", "true"}); err != nil || !filepath.IsAbs(call.path) {
		t.Fatalf("bare name: %v, exec %q", err, call.path)
	}
	pr.exec = func(string, []string, []string) error { return os.ErrPermission }
	if got := codeOrEmpty(pr.launch([]string{"/bin/true"})); got != "state.io_failed" {
		t.Fatalf("exec failure = %q", got)
	}
	if err := pr.launch(nil); err != nil {
		t.Fatalf("empty command line = %v", err)
	}
	f.env["HOME"] = ""
	if got := codeOrEmpty(pr.launch([]string{"/bin/true"})); got != "state.no_home" {
		t.Fatalf("no home = %q", got)
	}
}

func codeOrEmpty(err error) string {
	if err == nil {
		return ""
	}
	return codeOf(err)
}
