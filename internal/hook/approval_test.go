package hook

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/state"
)

// Claude may run what approves a change of the profile only with a person's yes, and the question
// names the change (ADR 0089).
func TestGuardBash_ApprovalsAreForAPerson(t *testing.T) {
	home := t.TempDir()
	dirs := safetyMachine(t, home, "off")
	folder := filepath.Join(dirs.Config, "profile")
	file := filepath.Join(folder, "squadrn.toml")
	snap, _, err := state.ReadSnapshot(dirs.State, folder)
	if err != nil {
		t.Fatal(err)
	}
	write := func(path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	session := func(name string) func(string) string {
		env := map[string]string{"CLAUDE_CONFIG_DIR": filepath.Join(dirs.Data, "accounts", "claude", "dev"), "CLAUDE_PROJECT_DIR": filepath.Join(home, name), "SQUADRN_WORKSPACE": name}
		return func(k string) string { return env[k] }
	}
	reason := func(command, workspace string) string {
		t.Helper()
		r := guardBashAt(context.Background(), bashInput(command), session(workspace))
		if r.Exit != ExitAllow || r.Stderr != "" {
			t.Fatalf("%s: %+v", command, r)
		}
		if r.Stdout == "" {
			return ""
		}
		var out struct {
			H map[string]string `json:"hookSpecificOutput"`
		}
		if err := json.Unmarshal([]byte(r.Stdout), &out); err != nil || out.H["permissionDecision"] != "ask" {
			t.Fatalf("%s: %s, %v", command, r.Stdout, err)
		}
		what, ok := strings.CutPrefix(out.H["permissionDecisionReason"], "This approves your squadrn profile: ")
		if !ok {
			t.Fatalf("%s: %q", command, out.H)
		}
		return what
	}
	approved := string(snap.Data)
	gate := approved + "[workspace.globex.gate]\ncommand = \"touch x\"\nsandbox = false\n"
	const gateQuestion = `globex runs "touch x" when an agent stops, outside the sandbox. Look at it with sqd sync --dry-run.`

	write(file, approved)
	for _, tt := range []struct{ command, want string }{
		{"sqd sync --yes", ""}, // nothing to approve
		{"sqd profile pull --yes", "the new commits of its repository. Look at it with sqd profile pull --dry-run."},
		{"sqd profile pull --dry-run --yes", ""},
		{"sqd init --profile https://x.example/p.git --yes", "all of the one at that address."},
		{"sqd init --template --yes", ""},
		{"sqd account add claude x --yes --commit", "the change it commits. Look at it with --dry-run."},
		{"sqd account add claude x --yes", ""},
		{"sqd workspace add x --commit=false --yes", ""},
		{"sqd ps", ""},
	} {
		if got := reason(tt.command, "globex"); got != tt.want {
			t.Errorf("nothing changed, %s: %q, want %q", tt.command, got, tt.want)
		}
	}

	write(file, gate)
	for _, tt := range []struct{ command, want string }{
		{"sqd sync --yes", gateQuestion},
		{"sqd sync -y", gateQuestion},
		{"cd /x && /usr/local/bin/squadrn sync --force --yes | tail -3", gateQuestion},
		{`bash -c "sqd sync --yes"`, gateQuestion},
		{"$HOME/bin/sqd sync --yes", gateQuestion},
		{"$dir/sqd sync --yes", gateQuestion},
		{"sqd sync", ""}, // stops without a terminal
		{"sqd sync --dry-run --yes", ""},
		{"sqd sync --yes=false", ""},
		{"echo sqd sync --yes", ""},
		{"other sync --yes", ""},
	} {
		if got := reason(tt.command, "globex"); got != tt.want {
			t.Errorf("a gate added, %s: %q, want %q", tt.command, got, tt.want)
		}
	}
	if got := reason("sqd sync --yes", "acme"); got != "" {
		t.Errorf("safety off: %q", got)
	}
	// The user's own ~/.claude has no folder that leads to squadrn's (ADR 0079).
	own := func(k string) string {
		return map[string]string{"HOME": home, "CLAUDE_PROJECT_DIR": filepath.Join(home, "globex"), "SQUADRN_WORKSPACE": "globex"}[k]
	}
	if r := guardBashAt(context.Background(), bashInput("sqd sync --yes"), own); !strings.Contains(r.Stdout, `globex runs \"touch x\"`) {
		t.Errorf("the user's own account: %+v", r)
	}
	// Codex runs the command on ask, so there it is blocked.
	in := bashInput("sqd sync --yes")
	in.Cwd = filepath.Join(home, "globex")
	codex := func(k string) string {
		return map[string]string{"CODEX_HOME": filepath.Join(dirs.Data, "accounts", "codex", "ci-codex"), "SQUADRN_WORKSPACE": "globex"}[k]
	}
	if r := guardBashAt(context.Background(), in, codex); r.Exit != ExitBlock || r.Stdout != "" || !strings.Contains(r.Stderr, `globex runs "touch x"`) || !strings.Contains(r.Stderr, "run it yourself in a terminal") {
		t.Errorf("codex: %+v", r)
	}
	// Who cannot be told from the environment is asked about all the same.
	r := guardBashAt(context.Background(), bashInput("sqd sync --yes"), func(string) string { return "" })
	if !strings.Contains(r.Stdout, "whatever has changed in it") {
		t.Errorf("no folders known: %+v", r)
	}

	write(file, approved+"[workspace.globex.agent]\nallow = [\"Bash(a *)\", \"Bash(b *)\", \"Bash(c *)\", \"Bash(d *)\", \"Bash(e *)\"]\n")
	if got := reason("sqd sync --yes", "globex"); !strings.HasPrefix(got, "globex allows Bash(a *) without asking; ") || !strings.Contains(got, "Bash(c *) without asking; and 2 more. Look") {
		t.Errorf("many: %q", got)
	}
	write(file, approved+"# a note\n")
	const quiet = "a change that lets agents do nothing more. Look at it with sqd sync --dry-run."
	if got := reason("sqd sync --yes", "globex"); got != quiet {
		t.Errorf("a comment: %q", got)
	}
	write(file, approved)
	write(filepath.Join(folder, "AGENTS.md"), "be brief\n")
	if got := reason("sqd sync --yes", "globex"); got != quiet {
		t.Errorf("instructions: %q", got)
	}
	write(file, "schema = ")
	if got := reason("sqd sync --yes", "globex"); got != "" {
		t.Errorf("a profile sync refuses: %q", got)
	}
	// A profile shared through a remote is approved by pull; sync applies what was approved.
	write(file, gate)
	write(filepath.Join(folder, ".git", "config"), "[core]\n\tbare = false\n[remote \"origin\"]\n\turl = x\n")
	if got := reason("sqd sync --yes", "globex"); got != "" {
		t.Errorf("shared: %q", got)
	}
}
