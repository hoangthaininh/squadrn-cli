package cli

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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
	stdout, stderr, err := tryOnTerminal(t, env, answers, args...)
	if err != nil {
		t.Fatalf("sqd %s: %v\nstdout:\n%s\nstderr:\n%s", strings.Join(args, " "), err, stdout, stderr)
	}
	return stdout, stderr
}

// tryOnTerminal is onTerminal for a run that may fail.
func tryOnTerminal(t *testing.T, env map[string]string, answers []string, args ...string) (string, string, error) {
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
	err := cmd.Execute()
	return readFile(t, stdout), readFile(t, stderr), err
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
		"",  // apply the sync plan: all of it was answered just now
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
	out, errOut := onTerminal(t, env, []string{"n", "n"}, "init")
	if !strings.Contains(out, "Next: sqd sync\n") {
		t.Errorf("sync never ran, so it is next:\n%s", out)
	}
	if strings.Contains(errOut, "as a workspace") || strings.Contains(errOut, "Apply these changes?") {
		t.Errorf("init on a set-up machine ran the guide:\n%s", errOut)
	}
	onTerminal(t, env, nil, "sync", "--yes")
	if out, _ = onTerminal(t, env, []string{"n", "n"}, "init"); !strings.Contains(out, "Next: sqd doctor\n") {
		t.Errorf("after sync the check is next:\n%s", out)
	}
	// A file that went missing stops claude, and sync writes it again.
	if err := os.Remove(filepath.Join(env["HOME"], ".local", "share", "squadrn", "workspaces", "app", "settings.json")); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init"}, {}} {
		if out, _ = onTerminal(t, env, []string{"n", "n"}, args...); !strings.Contains(out, "Next: sqd sync\n") {
			t.Errorf("sqd %q with a missing file:\n%s", args, out)
		}
	}
	if err := os.RemoveAll(filepath.Join(env["HOME"], ".local", "state", "squadrn", "approved")); err != nil {
		t.Fatal(err)
	}
	if out, _ = onTerminal(t, env, nil); !strings.Contains(out, "Next: sqd sync\n") {
		t.Errorf("with no approved profile:\n%s", out)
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

// signedInAgents is fakeAgents with a claude.ai sign-in in the user's own ~/.claude, and none in an
// account's folder.
var signedInAgents = strings.Replace(fakeAgents, `echo '{"loggedIn": false}' ;;`,
	`if [ -n "${CLAUDE_CONFIG_DIR:-}" ]; then echo '{"loggedIn": false}'
	else echo '{"loggedIn": true, "authMethod": "claude.ai", "email": "me@example.com"}'; fi ;;`, 1)

func writeProgram(t *testing.T, path, script string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(script), 0o700); err != nil { //nolint:gosec // a test stand-in
		t.Fatal(err)
	}
}

// withoutAgent is newMachine with only what init needs on PATH, so that an agent of the machine
// that runs the test stays out, and none of the names.
func withoutAgent(t *testing.T, dir string, names ...string) map[string]string {
	t.Helper()
	env := newMachine(t, dir)
	bin, _, _ := strings.Cut(env["PATH"], ":")
	for _, name := range names {
		if err := os.Remove(filepath.Join(bin, name)); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"git", "sh", "basename", "bwrap", "socat"} {
		if path, err := exec.LookPath(name); err == nil {
			if err := os.Symlink(path, filepath.Join(bin, name)); err != nil {
				t.Fatal(err)
			}
		}
	}
	env["PATH"] = bin
	t.Setenv("PATH", bin)
	return env
}

// withOwnClaude is newMachine for somebody who used Claude Code before squadrn.
func withOwnClaude(t *testing.T, dir string) map[string]string {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("macOS does not offer this until the Keychain was tried")
	}
	env := newMachine(t, dir)
	bin, _, _ := strings.Cut(env["PATH"], ":")
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte(signedInAgents), 0o700); err != nil { //nolint:gosec // a test stand-in
		t.Fatal(err)
	}
	return env
}

func readAt(t *testing.T, elem ...string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(elem...))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Claude Code first, squadrn later: init offers the one that is there, starts its workspace at
// basic, and there is nothing to sign in to (ADR 0079, ADR 0080).
func TestInitGuide_AdoptsTheClaudeThatIsThere(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "app")
	env := withOwnClaude(t, dir)
	out, errOut := onTerminal(t, env, []string{
		"y", "y", // the PATH and completion lines
		"", "", // use ~/.claude, as account personal
		"", "", // this folder as workspace app
		"y", // apply the sync plan
	}, "init", "--template")
	if !strings.Contains(errOut, "Use the Claude Code you already have in ~/.claude, with its sign-in and history?") {
		t.Errorf("no offer:\n%s", errOut)
	}
	for _, not := range []string{"Add a Claude account now?", "Sign in to", "for account personal?"} {
		if strings.Contains(errOut, not) {
			t.Errorf("asked %q:\n%s", not, errOut)
		}
	}
	if strings.Contains(out, "It starts clean") || strings.Contains(out, "sqd account login") {
		t.Errorf("stdout:\n%s", out)
	}
	config, prof := readAt(t, env["HOME"], ".config/squadrn/config.toml"), readAt(t, env["HOME"], ".config/squadrn/profile/squadrn.toml")
	if !strings.Contains(config, "[adopt]\nclaude = \"personal\"\n") {
		t.Errorf("config.toml:\n%s", config)
	}
	if !strings.Contains(prof, "[workspace.app.agent]\nsafety = \"basic\"\n") || strings.Contains(prof, "adopt") {
		t.Errorf("squadrn.toml:\n%s", prof)
	}
	if _, err := os.Lstat(filepath.Join(env["HOME"], ".claude")); err == nil {
		t.Error("init made ~/.claude")
	}
}

// No is no: the usual account, asked about once.
func TestInitGuide_KeepsOwnClaudeApart(t *testing.T) {
	env := withOwnClaude(t, filepath.Join(t.TempDir(), "app"))
	_, errOut := onTerminal(t, env, []string{"y", "y", "n", "y", "", "y", "", "y", "n"}, "init", "--template")
	if n := strings.Count(errOut, "you already have in ~/.claude"); n != 1 {
		t.Errorf("offered %d times:\n%s", n, errOut)
	}
	if strings.Contains(readAt(t, env["HOME"], ".config/squadrn/config.toml"), "adopt") {
		t.Error("adopted after no")
	}
	if strings.Contains(readAt(t, env["HOME"], ".config/squadrn/profile/squadrn.toml"), "safety") {
		t.Error("a level below full without adoption")
	}
}

// --yes never adopts.
func TestInitGuide_YesNeverAdopts(t *testing.T) {
	env := withOwnClaude(t, filepath.Join(t.TempDir(), "app"))
	_, errOut := onTerminal(t, env, nil, "init", "--template", "--yes")
	if strings.Contains(errOut, "~/.claude") || strings.Contains(readAt(t, env["HOME"], ".config/squadrn/config.toml"), "adopt") {
		t.Errorf("adopted or offered with --yes:\n%s", errOut)
	}
}

// In a profile that is there already the account may be a client's, so the offer names it and Enter
// says no.
func TestInitGuide_AsksForTheAccountOfAProfile(t *testing.T) {
	env := withOwnClaude(t, filepath.Join(t.TempDir(), "app"))
	dir := filepath.Join(env["HOME"], ".config", "squadrn", "profile")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	doc := "schema = 1\n[account.acme]\nagent = \"claude\"\nauth = \"subscription\"\n"
	if err := os.WriteFile(filepath.Join(dir, "squadrn.toml"), []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	_, errOut := onTerminal(t, env, []string{"y", "y", "", "y", "", "y", "n"}, "init")
	if !strings.Contains(errOut, "Use the Claude Code you already have in ~/.claude for account acme? [y/N]") {
		t.Errorf("no offer, or another default:\n%s", errOut)
	}
	if strings.Contains(readAt(t, env["HOME"], ".config/squadrn/config.toml"), "adopt") {
		t.Error("Enter adopted")
	}
}

// A profile from elsewhere is used only after a yes, said after what it lets agents do; no leaves the
// clone where it is, trusted by nobody, and init asks again (ADR 0089).
func TestInit_AsksBeforeItUsesAClone(t *testing.T) {
	env := newMachine(t, filepath.Join(t.TempDir(), "app"))
	remote := filepath.Join(t.TempDir(), "remote")
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", remote, "-c", "user.name=o", "-c", "user.email=o@acme.com"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %q: %v\n%s", args, err, out)
		}
	}
	if err := os.MkdirAll(remote, 0o700); err != nil {
		t.Fatal(err)
	}
	const profile = `schema = 1
[account.team]
agent = "claude"
auth  = "subscription"
[workspace.acme]
dir    = "~/acme"
claude = "team"
[workspace.acme.gate]
command = "touch x"
sandbox = false
`
	if err := os.WriteFile(filepath.Join(remote, "squadrn.toml"), []byte(profile), 0o600); err != nil {
		t.Fatal(err)
	}
	git("init", "-q")
	git("add", ".")
	git("commit", "-q", "-m", "first")
	config := filepath.Join(env["HOME"], ".config", "squadrn", "config.toml")
	trusted := func() bool {
		data, _ := os.ReadFile(config)
		return strings.Contains(string(data), "trusted_commit")
	}
	const says = `  acme  runs "touch x" when an agent stops, outside the sandbox`
	// Enter is no.
	for _, step := range []struct{ args, answers []string }{{[]string{"init", "--profile", "file://" + remote}, []string{""}}, {[]string{"init"}, []string{"n"}}} {
		out, errOut, err := tryOnTerminal(t, env, step.answers, step.args...)
		var code exitCode
		if !errors.As(err, &code) || code != 1 || trusted() {
			t.Fatalf("%q: %v, trusted %v\n%s", step.args, err, trusted(), out)
		}
		if !strings.Contains(out, says) || !strings.Contains(errOut, "Use this profile? [y/N]") || !strings.Contains(out, "Nothing uses the profile in ") || !strings.Contains(out, "Next: sqd init\n") {
			t.Errorf("%q:\n%s\n%s", step.args, out, errOut)
		}
		if _, err := os.Stat(filepath.Join(env["HOME"], ".local", "state", "squadrn", "approved")); err == nil {
			t.Errorf("%q: agents have the profile", step.args)
		}
	}
	out, errOut := onTerminal(t, env, []string{"y", "n", "n", "n", "n", "n"}, "init")
	if !strings.Contains(out, says) || !trusted() {
		t.Errorf("after a yes: trusted %v\n%s\n%s", trusted(), out, errOut)
	}
	// Trusted once, it is not asked about again.
	if out, errOut := onTerminal(t, env, []string{"n", "n", "n", "n"}, "init"); strings.Contains(errOut, "Use this profile?") || strings.Contains(out, says) {
		t.Errorf("asked again:\n%s\n%s", out, errOut)
	}
}

// Nobody else wrote the template, so there is nothing to ask.
func TestInit_TemplateIsNotAskedAbout(t *testing.T) {
	_, errOut, _ := guided(t, filepath.Join(t.TempDir(), "app"), []string{"n", "n", "n"}, "init", "--template")
	if strings.Contains(errOut, "Use this profile?") {
		t.Errorf("asked about the template:\n%s", errOut)
	}
}
