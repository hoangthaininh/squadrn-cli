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

// outside is a command that asks to leave the sandbox.
func outside(command string, flag any) Input {
	in := bashInput(command)
	if flag != nil {
		in.ToolInput["dangerouslyDisableSandbox"] = flag
	}
	return in
}

// asks returns what guard-bash asks about, "" when it has nothing to say, and fails on any other
// answer.
func asks(t *testing.T, name string, r Result) string {
	t.Helper()
	if r.Exit != ExitAllow || r.Stderr != "" {
		t.Fatalf("%s: exit %d, %q", name, r.Exit, r.Stderr)
	}
	if r.Stdout == "" {
		return ""
	}
	var out struct {
		H struct {
			Event    string `json:"hookEventName"`
			Decision string `json:"permissionDecision"`
			Reason   string `json:"permissionDecisionReason"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal([]byte(r.Stdout), &out); err != nil || out.H.Event != "PreToolUse" || out.H.Decision != "ask" {
		t.Fatalf("%s: %q, %v", name, r.Stdout, err)
	}
	command, ok := strings.CutPrefix(out.H.Reason, "squadrn allows ")
	command, rest, _ := strings.Cut(command, " without asking only in the sandbox.")
	if !ok || rest != " Run it there, or let the user decide." {
		t.Fatalf("%s: reason %q", name, out.H.Reason)
	}
	return command
}

// A command a toolchain preset allows runs without a question in the sandbox only; what else leaves
// it is for Claude Code to ask about (ADR 0088).
func TestGuardBash_PresetsHoldInTheSandbox(t *testing.T) {
	home := t.TempDir()
	dirs := safetyMachine(t, home, "basic")
	doc, err := os.ReadFile(state.SnapshotPath(dirs.State, filepath.Join(dirs.Config, "profile")))
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Replace(string(doc), "safety = \"basic\"\n", "safety = \"basic\"\ntoolchains = [\"npm\"]\n", 1) + "[workspace.globex.agent]\ntoolchains = [\"npm\", \"go\"]\nallow = [\"Bash(docker ps *)\"]\n"
	if err := state.WriteSnapshot(dirs.State, filepath.Join(dirs.Config, "profile"), state.Snapshot{Data: []byte(text)}); err != nil {
		t.Fatal(err)
	}
	session := func(name string) func(string) string {
		env := map[string]string{"CLAUDE_CONFIG_DIR": filepath.Join(dirs.Data, "accounts", "claude", "dev"), "CLAUDE_PROJECT_DIR": filepath.Join(home, name), "SQUADRN_WORKSPACE": name}
		return func(k string) string { return env[k] }
	}
	for _, tt := range []struct {
		name, workspace, command string
		flag                     any
		want                     string
	}{
		{"in the sandbox", "globex", "npm test", nil, ""},
		{"not asked to leave", "globex", "npm test", false, ""},
		{"out of it", "globex", "npm test", true, "npm test"},
		{"as text", "globex", "npm test", "true", "npm test"},
		{"with arguments", "globex", "go test ./... -race", true, "go test"},
		{"second in the line", "globex", "cd api && npm run lint --fix", true, "npm run lint"},
		{"behind a wrapper and a variable", "globex", "CI=1 timeout 60 npm test | tail -3", true, "npm test"},
		{"quoted", "globex", `"npm" 'test'`, true, "npm test"},
		{"in a substitution", "globex", `echo "$(npm test)"`, true, "npm test"},
		{"through another shell, where no rule reaches it", "globex", `bash -c "npm test"`, true, ""},
		{"only part of the words", "globex", "npm run build", true, ""},
		{"a word nobody knows", "globex", "npm $x", true, ""},
		{"half a word nobody knows", "globex", "npm test$x", true, ""},
		{"half a word a command gives", "globex", "npm test$(cat x)", true, ""},
		{"half a word a file gives", "globex", "npm test<(cat x)", true, ""},
		{"its name as an argument", "globex", "echo npm test", true, ""},
		{"no preset", "globex", "git push", true, ""},
		{"the user's own rule", "globex", "docker ps -a", true, ""},
		{"a toolchain the workspace does not have", "globex", "pnpm test", true, ""},
		{"no sandbox of squadrn's", "acme", "npm test", true, ""},
		{"a broken command", "globex", "npm test && echo $(( 1 + ))", true, "npm test"},
	} {
		if got := asks(t, tt.name, guardBashAt(context.Background(), outside(tt.command, tt.flag), session(tt.workspace))); got != tt.want {
			t.Errorf("%s: asks about %q, want %q", tt.name, got, tt.want)
		}
	}
	// A repository can name another workspace, or none; then any preset may be this one's.
	lies := func(k string) string {
		if k == "SQUADRN_WORKSPACE" {
			return "acme"
		}
		return session("globex")(k)
	}
	for _, getenv := range []func(string) string{lies, func(string) string { return "" }} {
		if got := asks(t, "in doubt", guardBashAt(context.Background(), outside("pnpm test", true), getenv)); got != "pnpm test" {
			t.Errorf("in doubt: asks about %q", got)
		}
	}
	// A command that is blocked stays blocked.
	r := guardBashAt(context.Background(), outside("npm test; git push --force", true), session("globex"))
	if r.Exit != ExitBlock || r.Stdout != "" || !strings.Contains(r.Stderr, whyPush) {
		t.Errorf("blocked too: %+v", r)
	}
}
