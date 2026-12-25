package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/profile"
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
	// sqd runs git in this process's environment, not in the map below: keep the machine's
	// own Git configuration (a signing requirement, an identity) out of the test.
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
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
		"y", // this folder as a workspace
		"",  // named my-app, after the folder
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
		"as a workspace, with account personal?", "Name for the workspace (Enter for my-app):", "Sign in to personal now?",
	} {
		if !strings.Contains(errOut, want) {
			t.Errorf("stderr lacks %q:\n%s", want, errOut)
		}
	}
	if strings.Contains(out, "Committed ") {
		t.Errorf("a profile kept on this machine needs no commit (ADR 0054):\n%s", out)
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

// On a terminal, sync shows a hand edit of a profile kept on this machine and applies it
// once the user approves it, with no commit and no git command (ADR 0054).
func TestSync_ApprovesALocalEditWithoutCommit(t *testing.T) {
	env := newMachine(t, filepath.Join(t.TempDir(), "app"))
	onTerminal(t, env, nil, "init", "--template", "--yes")
	onTerminal(t, env, nil, "account", "add", "claude", "solo", "--plan", "max", "--yes")
	onTerminal(t, env, nil, "workspace", "add", "app", "--yes")
	onTerminal(t, env, nil, "sync", "--yes")
	path := filepath.Join(env["HOME"], ".config", "squadrn", "profile", "squadrn.toml")
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("# noted by hand\n"); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	out, errOut := onTerminal(t, env, []string{"y"}, "sync")
	for _, want := range []string{"Changes to approve in ~/.config/squadrn/profile/squadrn.toml:", "+ # noted by hand"} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Committed ") || strings.Contains(out, "git -C") {
		t.Errorf("sync committed or sent the user to git:\n%s", out)
	}
	if !strings.Contains(errOut, "Approve these profile changes?") {
		t.Errorf("stderr lacks the question:\n%s", errOut)
	}
	// Approved, the edit is what agents run on: a second sync has nothing to ask.
	out, errOut = onTerminal(t, env, nil, "sync")
	if strings.Contains(out, "Changes to approve") || strings.Contains(errOut, "Approve these profile changes?") {
		t.Errorf("sync asked again about an approved edit:\nstdout:\n%s\nstderr:\n%s", out, errOut)
	}
}

// init run again on a machine already set up, as for a missing shell line, asks nothing of
// the guide: no workspace offer, no second sync.
func TestInitGuide_SetUpMachineIsLeftAlone(t *testing.T) {
	env := newMachine(t, filepath.Join(t.TempDir(), "app"))
	onTerminal(t, env, nil, "init", "--template", "--yes")
	onTerminal(t, env, nil, "account", "add", "claude", "solo", "--yes")
	onTerminal(t, env, nil, "workspace", "add", "app", "--yes")
	other := filepath.Join(t.TempDir(), "other")
	if err := os.MkdirAll(other, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(other)
	_, errOut := onTerminal(t, env, []string{"n", "n"}, "init")
	if strings.Contains(errOut, "as a workspace") || strings.Contains(errOut, "Apply these changes?") {
		t.Errorf("init on a set-up machine ran the guide:\n%s", errOut)
	}
}

// A folder named like a workspace the profile has gets no default name, and an answer that
// is taken is asked again.
func TestAskWorkspaceName_TakenIsAskedAgain(t *testing.T) {
	in := tempFile(t, "stdin")
	if _, err := in.WriteString("app\napp-two\n"); err != nil {
		t.Fatal(err)
	}
	if _, err := in.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	stdout, stderr := tempFile(t, "stdout"), tempFile(t, "stderr")
	a := &app{stdin: in, stdout: stdout, stderr: stderr, getenv: noEnv, color: "never",
		isTerminal: func(*os.File) bool { return true }}
	prof := &profile.Profile{Workspaces: map[string]profile.Workspace{"app": {Name: "app"}}}
	name, err := a.askWorkspaceName(prof, "app")
	if err != nil || name != "app-two" {
		t.Fatalf("askWorkspaceName = %q, %v; want app-two", name, err)
	}
	errOut := readFile(t, stderr)
	if !strings.Contains(errOut, "Name for the workspace:") || !strings.Contains(errOut, "The profile has a workspace app already.") {
		t.Errorf("want the plain question and the warning:\n%s", errOut)
	}
}

// A profile seeded into an empty team repository keeps the pushes for the end: the guide
// commits for the user, but only the user shares with the team.
func TestInitGuide_SeededProfileEndsWithThePush(t *testing.T) {
	env := newMachine(t, filepath.Join(t.TempDir(), "app"))
	bare := filepath.Join(t.TempDir(), "team.git")
	if out, err := exec.Command("git", "init", "-q", "--bare", bare).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	answers := []string{
		"n", "n", // no shell lines
		"y", "", "y", // a Claude account, named personal, its commit
		"y", "", "y", // this folder as workspace app, its commit
		"y", // apply the sync plan
		"n", // not signing in now
	}
	out, _ := onTerminal(t, env, answers, "init", "--profile", "file://"+bare)
	for _, want := range []string{"push -u origin HEAD", "git -C ~/.config/squadrn/profile push\n", "sqd account login personal"} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout lacks %q:\n%s", want, out)
		}
	}
}

// With several Claude accounts, workspace add on a terminal asks which one, again after a
// name that is not one of them (ADR 0045).
func TestWorkspaceAdd_AsksForTheAccount(t *testing.T) {
	env := newMachine(t, filepath.Join(t.TempDir(), "app"))
	onTerminal(t, env, nil, "init", "--template", "--yes")
	onTerminal(t, env, nil, "account", "add", "claude", "alpha", "--yes")
	onTerminal(t, env, nil, "account", "add", "claude", "beta", "--yes")
	out, errOut := onTerminal(t, env, []string{"gamma", "beta", "y"}, "workspace", "add", "app")
	if !strings.Contains(errOut, "Claude account for the workspace (alpha, beta):") ||
		!strings.Contains(errOut, "gamma is not a Claude account of the profile.") {
		t.Errorf("want the question and the warning:\n%s", errOut)
	}
	if !strings.Contains(out, `claude = "beta"`) {
		t.Errorf("want beta in the table:\n%s", out)
	}
}

// With skills of one's own in ~/.claude the guide asks whether the account may use them.
func TestInitGuide_OwnSetup(t *testing.T) {
	for answer, want := range map[string]bool{"y": true, "": false} {
		env := newMachine(t, filepath.Join(t.TempDir(), "app"))
		if err := os.MkdirAll(filepath.Join(env["HOME"], ".claude", "skills", "mine"), 0o700); err != nil {
			t.Fatal(err)
		}
		out, errOut := onTerminal(t, env, []string{
			"n", "n", // no shell lines
			"y", "", answer, // an account, named personal, with or without the setup
			"n", // no workspace
		}, "init", "--template")
		if !strings.Contains(errOut, "Use your own skills from ~/.claude in it") {
			t.Errorf("not asked:\n%s", errOut)
		}
		if got := strings.Contains(out, "own_setup = true"); got != want {
			t.Errorf("answer %q: own_setup %v, want %v:\n%s", answer, got, want, out)
		}
	}
}
