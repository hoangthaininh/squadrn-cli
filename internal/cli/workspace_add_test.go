package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
)

// A folder under a home reached through a symlink, as /var and /private/var on macOS, is
// still written with ~: the profile is shared, and ~ means each person's own home.
func TestHomeRelative_ThroughSymlinkedHome(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "real")
	if err := os.MkdirAll(filepath.Join(target, "code", "app"), 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "home")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	resolved, err := filepath.EvalSymlinks(filepath.Join(link, "code", "app"))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ dir, home, want string }{
		{resolved, link, "~/code/app"},
		{filepath.Join(link, "code", "app"), link, "~/code/app"},
		{"/elsewhere/app", link, "/elsewhere/app"},
	} {
		if got := homeRelative(c.dir, c.home); got != c.want {
			t.Errorf("homeRelative(%q, %q) = %q, want %q", c.dir, c.home, got, c.want)
		}
	}
}

// Two lines taken out of one startup file show as one change to it.
func TestUninstallDisplay_OneRowPerFile(t *testing.T) {
	u := uninstallPlan{lines: []state.LineRemoval{
		{Entry: state.Entry{Path: "/h/.zshrc"}, Found: true},
		{Entry: state.Entry{Path: "/h/.zshrc"}, Found: true},
	}}
	if got := u.display(); len(got) != 1 {
		t.Errorf("display() = %d rows, want 1: %+v", len(got), got)
	}
}

// A check runs what Claude wrote, so the suggestion is only for where the gate has a sandbox (ADR 0090).
func TestWorkspaceTable_SuggestsNoGateWithoutASandbox(t *testing.T) {
	table := func(safety profile.Safety) string {
		return workspaceTable("acme", "~/acme", map[profile.Agent]string{profile.AgentClaude: "one"}, safety, []string{"go"})
	}
	if got := strings.Contains(table(""), ".gate]"); got != (runtime.GOOS == "linux") {
		t.Errorf("full: suggested %v on %s", got, runtime.GOOS)
	}
	if got := table(profile.SafetyBasic); strings.Contains(got, ".gate]") || !strings.Contains(got, `toolchains = ["go"]`) {
		t.Errorf("basic:\n%s", got)
	}
}
