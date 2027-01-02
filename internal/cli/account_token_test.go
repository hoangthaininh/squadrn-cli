package cli

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

// fakeService is fakeAgents with a background service that runs until it is stopped.
const fakeService = `#!/bin/sh
root=$(dirname "$(dirname "$0")")
case "$1 $2" in
"--version ") echo "2.1.346 (Claude Code)" ;;
"auth status") [ -n "$CLAUDE_CODE_OAUTH_TOKEN" ] && m=oauth_token || m=claude.ai
	echo '{"loggedIn": true, "authMethod": "'$m'", "email": "'$(cat "$root/login" 2>/dev/null)'"}' ;;
"daemon status") [ ! -e "$root/stopped" ] ;;
"daemon stop") echo "$CLAUDE_CONFIG_DIR" > "$root/stopped" ;;
esac
`

// fakeStore is a pass that takes the value from the terminal, as pass insert does.
const fakeStore = `#!/bin/sh
case "$1" in
insert) value=$NEW_TOKEN; [ -n "$value" ] || read -r value; f="$HOME/.password-store/$3.gpg"; mkdir -p "$(dirname "$f")"; echo "$value" > "$f" ;;
show) cat "$HOME/.password-store/$2.gpg" ;;
esac
`

// fakeToken has the shape of a token.
const fakeToken = "tok-SENTINEL-0123456789-0123456789-0123456789-"

func tokenMachine(t *testing.T) map[string]string {
	t.Helper()
	env := newMachine(t, filepath.Join(t.TempDir(), "acme"))
	bin := strings.Split(env["PATH"], ":")[0]
	for name, body := range map[string]string{"claude": fakeService, "pass": fakeStore} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o700); err != nil { //nolint:gosec // a test stand-in
			t.Fatal(err)
		}
	}
	// The store's program runs in this process's environment, not in the map.
	t.Setenv("HOME", env["HOME"])
	t.Setenv("PATH", env["PATH"])
	folder := filepath.Join(env["HOME"], ".config", "squadrn", "profile")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	cwd, _ := os.Getwd()
	doc := "schema = 1\n[account.acme]\nagent = \"claude\"\nauth  = \"subscription\"\n[workspace.acme]\ndir = \"" + cwd + "\"\nclaude = \"acme\"\n"
	if err := os.WriteFile(filepath.Join(folder, "squadrn.toml"), []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	return env
}

// On a terminal one command does it all: the store's program takes the token, the profile
// changes, sync applies it, and the service with the old sign-in ends. The token shows nowhere.
func TestAccountToken_Guided(t *testing.T) {
	env := tokenMachine(t)
	secretFlag := "--secret=pass:claude/acme" // the default on Linux
	out, errOut := onTerminal(t, env, []string{fakeToken + "1", "", "", "y", "y", "y"}, "account", "token", "acme", secretFlag)
	year := time.Now().AddDate(1, 0, 0).Format(time.DateOnly)
	for _, want := range []string{
		"run claude setup-token", "signed in as the owner of acme:", "pass asks for it twice", "+ auth  = \"oauth-token\"", "+ secret_expires = \"" + year + "\"",
		"acme signs in with the token at pass:claude/acme.", "1. sqd run claude --account acme", "2. sqd account logout acme",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout lacks %q:\n%s\nstderr:\n%s", want, out, errOut)
		}
	}
	if strings.Contains(out+errOut, "SENTINEL") {
		t.Error("the token was printed")
	}
	stopped, err := os.ReadFile(filepath.Join(filepath.Dir(env["HOME"]), "stopped"))
	if err != nil || !strings.HasSuffix(strings.TrimSpace(string(stopped)), "accounts/claude/acme") {
		t.Errorf("daemon stop ran for %q, %v", stopped, err)
	}

	// The renewal's change is the only one, and it was agreed to: sync does not ask about it again.
	// It is the same command, a new token, the profile changed only when its day does.
	// The answers are a file here, which squadrn reads ahead, so pass gets this one otherwise.
	t.Setenv("NEW_TOKEN", fakeToken+"2")
	out, errOut = onTerminal(t, env, []string{"", "2099-01-31", "", ""}, "account", "token", "acme")
	if !strings.Contains(errOut, "There is a token at pass:claude/acme already.") || !strings.Contains(out, "+ secret_expires = \"2099-01-31\"") {
		t.Errorf("renewal:\n%s\n%s", out, errOut)
	}
	if strings.Contains(out, "Changes to approve") {
		t.Errorf("sync asked about the same change again:\n%s", out)
	}
	if strings.Contains(out, "account logout") {
		t.Errorf("renewal names a login to sign out:\n%s", out)
	}
	if stored, _ := os.ReadFile(filepath.Join(env["HOME"], ".password-store", "claude", "acme.gpg")); string(stored) != fakeToken+"2\n" {
		t.Errorf("the store holds %q", stored)
	}
}

// Nobody but the owner knows whose a token is: the command asks, offering the login the folder
// has, and --identity says it for a token that is there, which stays as it is (ADR 0085).
func TestAccountToken_AsksWhoseItIs(t *testing.T) {
	env := tokenMachine(t)
	path := filepath.Join(env["HOME"], ".config", "squadrn", "profile", "squadrn.toml")
	login := filepath.Join(filepath.Dir(env["HOME"]), "login")
	t.Setenv("NEW_TOKEN", fakeToken+"1")
	identity := func() string {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if m := regexp.MustCompile(`(?m)^identity *= (.*)$`).FindSubmatch(data); m != nil {
			return string(m[1])
		}
		return ""
	}
	token := []string{"account", "token", "acme", "--secret=pass:claude/acme"}
	for _, step := range []struct {
		name, login string
		answers     []string
		args        []string
		asked, want string
	}{
		{"nothing known, left out", "", []string{"", "", "y", "y", "y"}, token, "An email (Enter to leave it out):", ""},
		{"no email, then one", "", []string{"", "", "dev", "dev@acme.com", "y", "y"}, token, `"dev" is not an email address`, `"dev@acme.com"`},
		{"the profile's, kept", "old@acme.com", []string{"", "", "", "y", "y"}, token, "(Enter for dev@acme.com, - to leave it out)?", `"dev@acme.com"`},
		{"taken out", "", []string{"", "", "-", "y", "y"}, token, "(Enter for dev@acme.com", ""},
		{"the login of the folder", "old@acme.com", []string{"", "", "", "y", "y"}, token, "(Enter for old@acme.com", `"old@acme.com"`},
		{"said alone", "", []string{"y", "y"}, []string{"account", "token", "acme", "--identity=new@acme.com"}, "", `"new@acme.com"`},
	} {
		if err := os.WriteFile(login, []byte(step.login), 0o600); err != nil {
			t.Fatal(err)
		}
		if step.name == "said alone" { // not even the day it lacks is asked for
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, regexp.MustCompile(`(?m)^secret_expires.*\n`).ReplaceAll(data, nil), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		out, errOut := onTerminal(t, env, step.answers, step.args...)
		if got := identity(); got != step.want || !strings.Contains(errOut, step.asked) {
			t.Errorf("%s: identity %s, want %s; asked:\n%s", step.name, got, step.want, errOut)
		}
		if step.name == "said alone" {
			if strings.Contains(errOut, "There is a token") || strings.Contains(errOut, "Resolving") || strings.Contains(errOut, "Last day") {
				t.Errorf("--identity alone went to the token:\n%s", errOut)
			}
			if !strings.Contains(out, "The profile says that acme is the account of new@acme.com.") || strings.Contains(out, "sqd run claude") {
				t.Errorf("--identity alone said:\n%s", out)
			}
		}
	}
}

// Commits nobody approved stop sync, so they stop the command first: no token is asked for or
// stored, and the profile stays.
func TestAccountToken_NeedsAnApprovedProfile(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not installed")
	}
	env := tokenMachine(t)
	link := filepath.Join(strings.Split(env["PATH"], ":")[0], "git")
	if err := os.Remove(link); err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	if err := os.Symlink(git, link); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(env["HOME"], ".config", "squadrn")
	folder := filepath.Join(config, "profile")
	run := func(args ...string) string {
		t.Helper()
		args = append([]string{"-C", folder, "-c", "user.name=Owner", "-c", "user.email=owner@acme.com", "-c", "commit.gpgsign=false"}, args...)
		out, err := exec.Command(git, args...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	run("init", "-q")
	run("add", "squadrn.toml")
	run("commit", "-q", "-m", "one")
	trusted := run("rev-parse", "HEAD")
	run("commit", "-q", "--allow-empty", "-m", "two")
	if err := os.WriteFile(filepath.Join(config, "config.toml"), []byte("trusted_commit = \""+trusted+"\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	out := tempFile(t, "out")
	a := &app{stdin: tempFile(t, "in"), stdout: out, stderr: tempFile(t, "err"), getenv: func(k string) string { return env[k] },
		color: "never", isTerminal: func(*os.File) bool { return true }}
	cmd := a.newRootCmd()
	cmd.SetArgs([]string{"account", "token", "acme", "--secret=pass:claude/acme"})
	var e *msg.Error
	if err := cmd.Execute(); !errors.As(err, &e) || e.Code != "profile.not_approved" {
		t.Errorf("err = %v, want profile.not_approved", err)
	}
	if said, _ := os.ReadFile(out.Name()); strings.Contains(string(said), "setup-token") {
		t.Errorf("it asked for a token:\n%s", said)
	}
	if _, err := os.Stat(filepath.Join(env["HOME"], ".password-store")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a token was stored: %v", err)
	}
	if changed := run("status", "--porcelain"); changed != "" {
		t.Errorf("the profile changed: %s", changed)
	}
}

// Without pass there is nothing to store the token with, and the profile stays.
func TestAccountToken_NeedsTheStore(t *testing.T) {
	env := tokenMachine(t)
	bin := strings.Split(env["PATH"], ":")[0]
	if err := os.Remove(filepath.Join(bin, "pass")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin) // the machine may have a real pass
	a := &app{stdin: tempFile(t, "in"), stdout: tempFile(t, "out"), stderr: tempFile(t, "err"), getenv: func(k string) string { return env[k] },
		color: "never", isTerminal: func(*os.File) bool { return true }}
	cmd := a.newRootCmd()
	cmd.SetArgs([]string{"account", "token", "acme", "--secret=pass:claude/acme"})
	var e *msg.Error
	if err := cmd.Execute(); !errors.As(err, &e) || e.Code != "dependency.missing" {
		t.Errorf("err = %v, want dependency.missing", err)
	}
}

// What was typed is no token, such as the password of the store: the command stops before the
// profile changes, and the next run offers to replace it.
func TestAccountToken_NotAToken(t *testing.T) {
	env := tokenMachine(t)
	path := filepath.Join(env["HOME"], ".config", "squadrn", "profile", "squadrn.toml")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	out, stderr := tempFile(t, "out"), tempFile(t, "err")
	a := &app{stdin: tempFile(t, "in"), stdout: out, stderr: stderr, getenv: func(k string) string { return env[k] },
		color: "never", isTerminal: func(*os.File) bool { return true }}
	cmd := a.newRootCmd()
	cmd.SetArgs([]string{"account", "token", "acme", "--secret=pass:claude/acme"})
	t.Setenv("NEW_TOKEN", "hunter2-SENTINEL")
	var e *msg.Error
	if err := cmd.Execute(); !errors.As(err, &e) || e.Code != "auth.token_malformed" {
		t.Fatalf("err = %v, want auth.token_malformed", err)
	}
	if after, _ := os.ReadFile(path); string(after) != string(before) {
		t.Errorf("the profile changed:\n%s", after)
	}
	said, _ := os.ReadFile(out.Name())
	warned, _ := os.ReadFile(stderr.Name())
	if strings.Contains(string(said)+string(warned)+e.Error(), "SENTINEL") {
		t.Error("what was typed was printed")
	}

	t.Setenv("NEW_TOKEN", fakeToken+"1")
	stdout, errOut := onTerminal(t, env, []string{"", "", "", "y", "y", "y"}, "account", "token", "acme", "--secret=pass:claude/acme") // Enter replaces it
	if !strings.Contains(stdout, "acme signs in with the token at pass:claude/acme.") {
		t.Errorf("the second run:\n%s\n%s", stdout, errOut)
	}
}
