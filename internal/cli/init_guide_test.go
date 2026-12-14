package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fakeAgents is a claude and a codex that answer --version with tested versions, claude auth
// status as signed out, and anything else, such as the sign-in itself, with a line.
const fakeAgents = `#!/bin/sh
case "$(basename "$0") $1 $2" in
"claude --version "*) echo "2.1.346 (Claude Code)" ;;
"codex --version "*) echo "codex-cli 0.177.4" ;;
"claude auth status") echo '{"loggedIn": false}' ;;
*) echo "fake $(basename "$0") $*" ;;
esac
`

// guided runs sqd with args in dir as if on a terminal, the answers typed one per line, on
// a machine with no squadrn yet. It returns stdout and stderr (where questions go) and HOME.
func guided(t *testing.T, dir string, answers []string, args ...string) (string, string, string) {
	t.Helper()
	env := newMachine(t, dir)
	out, errOut := onTerminal(t, env, answers, args...)
	return out, errOut, env["HOME"]
}

// newMachine is a HOME with no squadrn, fake agents first on PATH and dir as the current
// folder; it returns the environment.
func newMachine(t *testing.T, dir string) map[string]string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	root := t.TempDir()
	home, bin := filepath.Join(root, "home"), filepath.Join(root, "bin")
	for _, d := range []string{home, bin, dir} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"claude", "codex"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(fakeAgents), 0o700); err != nil { //nolint:gosec // a test stand-in
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	return map[string]string{
		"HOME": home, "PATH": bin + ":/usr/bin:/bin", "SHELL": "/bin/zsh", "GIT_CONFIG_NOSYSTEM": "1", "NO_COLOR": "1",
	}
}

// onTerminal runs sqd with args as if on a terminal, the answers typed one per line.
func onTerminal(t *testing.T, env map[string]string, answers []string, args ...string) (string, string) {
	t.Helper()
	in := tempFile(t, "stdin")
	if _, err := in.WriteString(strings.Join(answers, "\n") + "\n"); err != nil {
		t.Fatal(err)
	}
	if _, err := in.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	stdout, stderr := tempFile(t, "stdout"), tempFile(t, "stderr")
	a := &app{stdin: in, stdout: stdout, stderr: stderr, getenv: func(k string) string { return env[k] },
		color: "never", isTerminal: func(*os.File) bool { return true }}
	cmd := a.newRootCmd()
	cmd.SetArgs(args)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("sqd %s: %v\nstdout:\n%s\nstderr:\n%s", strings.Join(args, " "), err, readFile(t, stdout), readFile(t, stderr))
	}
	return readFile(t, stdout), readFile(t, stderr)
}

// A person alone answers a few questions and ends with a synced workspace and the sign-in
// offered (ADR 0044): no git command, no profile pull, no flag to look up.
func TestInitGuide_TemplateToFirstSession(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "My App")
	answers := []string{
		"y", "y", // the PATH and completion lines
		"y", "", // a Claude account with the default name
		"y", // this folder as workspace my-app
		"y", // apply the sync plan
		"n", // not signing in now
	}
	out, errOut, home := guided(t, dir, answers, "init", "--template")
	for _, want := range []string{
		"Added account personal to the profile.",
		"Added workspace my-app to the profile.",
		"Applied ",
		"Open a new shell to start using the shims.",
		"Next: sqd account login personal",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout lacks %q:\n%s", want, out)
		}
	}
	for _, want := range []string{
		"Add a Claude account now?", "Name for the account (Enter for personal):",
		"as workspace my-app, with account personal?", "Sign in to personal now?",
	} {
		if !strings.Contains(errOut, want) {
			t.Errorf("stderr lacks %q:\n%s", want, errOut)
		}
	}
	if strings.Count(out, "Committed ") != 2 {
		t.Errorf("want both tables committed:\n%s", out)
	}
	if strings.Contains(out, "git -C") || strings.Contains(out, "profile pull") {
		t.Errorf("the guide left a git step:\n%s", out)
	}
	toml, err := os.ReadFile(filepath.Join(home, ".config", "squadrn", "profile", "squadrn.toml"))
	if err != nil || !strings.Contains(string(toml), "[workspace.my-app]") {
		t.Errorf("profile lacks the workspace: %v\n%s", err, toml)
	}
}

// Answering no to the first question ends the guide with the command it would have run.
func TestInitGuide_NoEndsWithNextSteps(t *testing.T) {
	out, _, _ := guided(t, filepath.Join(t.TempDir(), "app"), []string{"n", "n", "n"}, "init", "--template")
	if !strings.Contains(out, "Next: sqd account add claude <name>") {
		t.Errorf("want the account step:\n%s", out)
	}
	if strings.Contains(out, "Added account") {
		t.Errorf("added an account after no:\n%s", out)
	}
}

// --yes keeps init a script: no guide, the next steps as before.
func TestInitGuide_YesSkipsTheGuide(t *testing.T) {
	out, errOut, _ := guided(t, filepath.Join(t.TempDir(), "app"), nil, "init", "--template", "--yes")
	if strings.Contains(errOut, "Add a Claude account now?") {
		t.Errorf("--yes asked:\n%s", errOut)
	}
	if !strings.Contains(out, "Next: sqd account add claude <name>") {
		t.Errorf("want the next steps:\n%s", out)
	}
}

func TestFolderName(t *testing.T) {
	for in, want := range map[string]string{
		"My App": "my-app", "api_v2": "api-v2", "--x--": "x", "Ünïcode": "n-code",
		strings.Repeat("a", 40): strings.Repeat("a", 32),
	} {
		if got := folderName(in); got != want {
			t.Errorf("folderName(%q) = %q, want %q", in, got, want)
		}
	}
}

// On a terminal, sync shows a hand edit of a profile kept on this machine and commits and
// approves it once the user agrees, instead of sending them to git (ADR 0044).
func TestSync_OffersToCommitALocalEdit(t *testing.T) {
	env := newMachine(t, filepath.Join(t.TempDir(), "app"))
	onTerminal(t, env, nil, "init", "--template", "--yes")
	onTerminal(t, env, nil, "account", "add", "claude", "solo", "--plan", "max", "--yes")
	onTerminal(t, env, nil, "workspace", "add", "app", "--yes")
	path := filepath.Join(env["HOME"], ".config", "squadrn", "profile", "squadrn.toml")
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("# noted by hand\n"); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	out, errOut := onTerminal(t, env, []string{"y", "y"}, "sync")
	for _, want := range []string{"Changes not committed in ~/.config/squadrn/profile:", "+# noted by hand", "Committed "} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout lacks %q:\n%s", want, out)
		}
	}
	if !strings.Contains(errOut, "Commit these changes and approve them?") {
		t.Errorf("stderr lacks the question:\n%s", errOut)
	}
}
