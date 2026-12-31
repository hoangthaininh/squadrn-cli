package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rogpeppe/go-internal/testscript"

	"github.com/hoangthaininh/squadrn-cli/internal/cli"
	"github.com/hoangthaininh/squadrn-cli/internal/compat"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
)

const cliPackage = "github.com/hoangthaininh/squadrn-cli/internal/cli"

func TestMain(m *testing.M) {
	testscript.Main(m, map[string]func(){
		"sqd":     func() { isolateCoverage(); slowProbes(); os.Exit(run()) },
		"squadrn": func() { isolateCoverage(); slowProbes(); os.Exit(run()) },
		"claude":  func() { isolateCoverage(); os.Exit(run()) },
		"codex":   func() { isolateCoverage(); os.Exit(run()) },
		// The link sqd ide vscode makes for editors.
		"claude-ide": func() { isolateCoverage(); os.Exit(run()) },
	})
}

// slowProbes gives each probe of sqd doctor 10 s instead of 2. The scripts check what doctor
// reports, not how fast: on a loaded CI runner, with coverage on, a probe of squadrn
// internal launch took more than 2.7 s and turned a clean machine into a warning. The
// budget itself is held by a unit test in internal/doctor.
func slowProbes() { cli.SetProbeTimeout(10 * time.Second) }

func TestScript(t *testing.T) {
	if dir := os.Getenv("GOCOVERDIR"); dir != "" {
		// Runs after the parallel scripts, so every child has exited.
		t.Cleanup(func() { gatherCoverage(t, dir) })
	}
	testscript.Run(t, testscript.Params{
		Dir:   filepath.Join("..", "..", "testdata", "script"),
		Setup: setupRanges,
		Cmds: map[string]func(*testscript.TestScript, bool, []string){
			"machine": cmdMachine, "fresh": cmdFresh, "holdlock": cmdHoldLock, "snapshot": cmdSnapshot,
			"approve": cmdApprove, "socket": cmdSocket,
		},
	})
}

// cmdSocket makes a socket and puts its path in $NAME, as a session's inbox is one. Its folder is
// short, unlike $WORK: a socket's path has about 100 characters at most.
func cmdSocket(ts *testscript.TestScript, neg bool, args []string) {
	if neg || len(args) != 1 {
		ts.Fatalf("usage: socket NAME")
	}
	dir, err := os.MkdirTemp("", "sq")
	ts.Check(err)
	ts.Defer(func() { _ = os.RemoveAll(dir) })
	path := filepath.Join(dir, "s")
	l, err := net.Listen("unix", path)
	ts.Check(err)
	ts.Defer(func() { _ = l.Close() })
	ts.Setenv(args[0], path)
}

// setupRanges gives scripts the tested range of each agent from agents.toml, so raising
// max_version (agent-compat.yml, ADR 0051) changes no script: $CLAUDE_MIN, $CLAUDE_MAX,
// $CLAUDE_CEILING, the same for CODEX, and $CLAUDE_NEWER, a release past the range and below
// the ceiling.
func setupRanges(env *testscript.Env) error {
	for _, name := range []string{"claude", "codex"} {
		a, _ := compat.For(name)
		prefix := strings.ToUpper(name)
		env.Setenv(prefix+"_MIN", a.MinVersion)
		env.Setenv(prefix+"_MAX", a.MaxVersion)
		env.Setenv(prefix+"_CEILING", a.Ceiling)
		env.Setenv(prefix+"_NEWER", nextPatch(a.MaxVersion))
	}
	return nil
}

// nextPatch is v with its patch number raised by one.
func nextPatch(v string) string {
	p, _ := compat.ParseVersion(v)
	return fmt.Sprintf("%d.%d.%d", p.Major, p.Minor, p.Patch+1)
}

// machineProfile is the profile of the machine scripts get from the machine command.
const machineProfile = `schema = 1
[account.acme-claude]
agent = "claude"
plan  = "max"
auth  = "subscription"
[account.globex-claude]
agent = "claude"
plan  = "max"
auth  = "subscription"
[account.home-claude]
agent = "claude"
plan  = "max"
auth  = "subscription"
[account.acme-codex]
agent = "codex"
auth  = "subscription"
[workspace.acme]
dir    = "~/work/acme"
claude = "acme-claude"
codex  = "acme-codex"
[workspace.acme.agent]
tier = "fast"
[workspace.globex]
dir    = "~/work/acme/globex"
claude = "globex-claude"
[workspace.shared]
dir    = "~/work/shared"
claude = "acme-claude"
[workspace.home]
dir    = "~/code"
claude = "home-claude"
[tier.claude.max]
fast = "haiku"
balanced = "sonnet"
deep = "opus"
[tier.codex]
fast = "gpt-6-luna"
balanced = "gpt-6.2-sol"
deep = "gpt-6.2-sol"
`

// fakeAgent stands in for a real agent: it prints its arguments and its environment.
const fakeAgent = "#!/bin/sh\necho \"real $(basename \"$0\") args: $*\"\nenv | sort\n"

// cmdMachine sets squadrn up as sync would, under HOME=$WORK/home: the profile and its
// approved snapshot, the account folders, the workspace settings files, the shim folder linking claude and codex to this
// test binary, and fake real agents in $WORK/fake. PATH is the shim folder, the fake agents,
// then the folder of the test commands; the workspace folders exist and the core plugin is
// left for the shim to unpack.
func cmdMachine(ts *testscript.TestScript, neg bool, args []string) {
	if neg || len(args) != 0 {
		ts.Fatalf("usage: machine")
	}
	home := ts.MkAbs("home")
	data := filepath.Join(home, ".local", "share", "squadrn")
	write := func(path, content string, mode os.FileMode) {
		ts.Check(os.MkdirAll(filepath.Dir(path), 0o700))
		ts.Check(os.WriteFile(path, []byte(content), mode))
	}
	write(filepath.Join(home, ".config", "squadrn", "profile", "squadrn.toml"), machineProfile, 0o600)
	ts.Check(state.WriteSnapshot(filepath.Join(home, ".local", "state", "squadrn"), filepath.Join(home, ".config", "squadrn", "profile"), state.Snapshot{Data: []byte(machineProfile)}))
	for _, acct := range []string{"claude/acme-claude", "claude/globex-claude", "claude/home-claude", "codex/acme-codex"} {
		ts.Check(os.MkdirAll(filepath.Join(data, "accounts", acct), 0o700))
	}
	for _, ws := range []string{"acme", "globex", "shared", "home"} {
		write(filepath.Join(data, "workspaces", ws, "settings.json"), "{}\n", 0o600)
	}
	for _, dir := range []string{"work/acme/api", "work/acme/globex", "work/shared", "code", "elsewhere"} {
		ts.Check(os.MkdirAll(filepath.Join(home, dir), 0o700))
	}
	sqd, err := exec.LookPath("sqd")
	ts.Check(err)
	bin := filepath.Dir(sqd)
	shims := filepath.Join(data, "shims")
	fake := ts.MkAbs("fake")
	for _, name := range []string{"claude", "codex"} {
		ts.Check(os.MkdirAll(shims, 0o700))
		ts.Check(os.Symlink(filepath.Join(bin, name), filepath.Join(shims, name)))
		write(filepath.Join(fake, name), fakeAgent, 0o755)
	}
	ts.Setenv("HOME", home)
	ts.Setenv("PATH", strings.Join([]string{shims, fake, bin, "/usr/bin", "/bin"}, string(os.PathListSeparator)))
}

// versionedAgent stands in for a real agent that sync detects: --version and --help answer
// like the real ones (the help's Commands section has a wrapped description and an alias),
// claude auth status, claude plugin list and codex login status answer as signed in with
// the core plugin loaded, anything else prints its arguments and environment. FAKE_CLAUDE_VERSION and FAKE_CODEX_VERSION override
// the versions, which default to ones compat has tested.
const versionedAgent = `#!/bin/sh
name=$(basename "$0")
case "$1" in
--version)
	if [ "$name" = claude ]; then echo "${FAKE_CLAUDE_VERSION:-2.1.337} (Claude Code)"; else echo "codex-cli ${FAKE_CODEX_VERSION:-0.171.0}"; fi ;;
--help)
	cat <<'HELP'
Usage: agent [options] [command] [prompt]

Options:
  -h, --help              Show help

Commands:
  agents [options]        List configured agents
  plugin|plugins          Manage plugins; this description wraps
                          onto a second line
  workflows               Run workflows

HELP
	;;
*)
	case "$name $1 $2" in
	"claude auth login"|"claude auth logout"|"codex login "|"codex login --with-api-key"|"codex logout ")
		# The official sign-in and sign-out: show what squadrn passed, read a key from stdin.
		[ "$2" = --with-api-key ] && read -r key && echo "key on stdin: ${#key} bytes"
		echo "fake $name $*"
		echo "CLAUDE_CONFIG_DIR=${CLAUDE_CONFIG_DIR-unset} CODEX_HOME=${CODEX_HOME-unset} ANTHROPIC_API_KEY=${ANTHROPIC_API_KEY-unset}"
		exit "${FAKE_LOGIN_EXIT:-0}" ;;
	"claude auth status")
		# Signed in to the account folder it was started for; FAKE_AUTH_METHOD overrides how,
		# FAKE_LOGGED_IN=false signs it out.
		printf '{"loggedIn": %s, "authMethod": "%s", "email": "%s", "configDirectory": "%s", "apiKeySource": "sk-ant-fake-key-from-status"}\n' \
			"${FAKE_LOGGED_IN:-true}" "${FAKE_AUTH_METHOD:-claude.ai}" "${FAKE_EMAIL:-dev@acme.com}" "$CLAUDE_CONFIG_DIR"
		exit 0 ;;
	"claude plugin list")
		echo '[{"id": "squadrn-core@inline", "enabled": true}]'
		exit 0 ;;
	"codex login status")
		# Signed out, codex exits 1: FAKE_CODEX_STATUS_EXIT=1 with FAKE_CODEX_STATUS.
		echo "${FAKE_CODEX_STATUS:-Logged in using ChatGPT}" >&2
		exit "${FAKE_CODEX_STATUS_EXIT:-0}" ;;
	"claude daemon stop")
		# The supervisor of one config folder: FAKE_DAEMON_LOG records each stop.
		[ -n "${FAKE_DAEMON_LOG:-}" ] && echo "$* CLAUDE_CONFIG_DIR=$CLAUDE_CONFIG_DIR" >> "$FAKE_DAEMON_LOG"
		exit "${FAKE_DAEMON_STOP_EXIT:-0}" ;;
	"claude daemon status")
		# Exits 1 when no supervisor runs, as the CLI reference says.
		exit "${FAKE_DAEMON_STATUS_EXIT:-1}" ;;
	esac
	echo "real $name args: $*"; env | sort ;;
esac
`

// cmdFresh sets up a machine before its first sync, under HOME=$WORK/home: the profile of
// cmdMachine and the workspace folders, nothing of squadrn's own. Fake agents that answer
// --version and --help, and stand-ins for bwrap, socat and git, are in $WORK/fake. PATH is the shim folder (empty until sync makes
// the links), the fake agents, then the folder of the test commands.
func cmdFresh(ts *testscript.TestScript, neg bool, args []string) {
	if neg || len(args) != 0 {
		ts.Fatalf("usage: fresh")
	}
	home := ts.MkAbs("home")
	profile := filepath.Join(home, ".config", "squadrn", "profile", "squadrn.toml")
	ts.Check(os.MkdirAll(filepath.Dir(profile), 0o700))
	ts.Check(os.WriteFile(profile, []byte(machineProfile), 0o600))
	for _, dir := range []string{"work/acme/api", "work/acme/globex", "work/shared", "code"} {
		ts.Check(os.MkdirAll(filepath.Join(home, dir), 0o700))
	}
	fake := ts.MkAbs("fake")
	ts.Check(os.MkdirAll(fake, 0o700))
	shared, err := freshPrograms()
	ts.Check(err)
	for _, name := range []string{"claude", "codex", "bwrap", "socat", "git"} {
		ts.Check(os.Symlink(filepath.Join(shared, name), filepath.Join(fake, name)))
	}
	sqd, err := exec.LookPath("sqd")
	ts.Check(err)
	shims := filepath.Join(home, ".local", "share", "squadrn", "shims")
	ts.Setenv("HOME", home)
	ts.Setenv("PATH", strings.Join([]string{shims, fake, filepath.Dir(sqd), "/usr/bin", "/bin"}, string(os.PathListSeparator)))
}

// freshPrograms writes the programs of cmdFresh once for the whole test run, and each script
// links to them. macOS checks every new executable the first time it runs, and with dozens of
// scripts each writing its own copies, the checks queue up for seconds, past doctor's time
// limit. What doctor looks for besides the agents is there too, so scripts do not depend on
// the runner: the sandbox tools of Linux, and a git that answers at once (the macOS
// /usr/bin/git is an xcrun stub that can take seconds on a cold runner).
// fakeGit answers --version and fails everything else as git does outside a repository, so
// the profile of cmdFresh is a folder that is not a Git repository.
const fakeGit = `#!/bin/sh
for arg; do
	[ "$arg" = --version ] && { echo 'git version 2.47.1'; exit 0; }
done
echo 'fatal: not a git repository (or any of the parent directories): .git' >&2
exit 128
`

var freshPrograms = sync.OnceValues(func() (string, error) {
	dir, err := os.MkdirTemp("", "squadrn-fresh")
	if err != nil {
		return "", err
	}
	programs := map[string]string{
		"claude": versionedAgent, "codex": versionedAgent,
		"bwrap": "#!/bin/sh\n", "socat": "#!/bin/sh\n", "git": fakeGit,
	}
	for name, body := range programs {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o755); err != nil { //nolint:gosec // a test program
			return "", err
		}
	}
	return dir, nil
})

// cmdApprove copies the profile folder's squadrn.toml into the approved snapshot agents and
// hooks read, as sync does once the content is approved (ADR 0037).
func cmdApprove(ts *testscript.TestScript, neg bool, args []string) {
	if neg || len(args) != 0 {
		ts.Fatalf("usage: approve")
	}
	home := ts.Getenv("HOME")
	dir := filepath.Join(home, ".config", "squadrn", "profile")
	data, err := os.ReadFile(filepath.Join(dir, "squadrn.toml"))
	ts.Check(err)
	ts.Check(state.WriteSnapshot(filepath.Join(home, ".local", "state", "squadrn"), dir, state.Snapshot{Data: data}))
}

// cmdHoldLock takes squadrn's process lock in $HOME/.local/state/squadrn until the script
// ends, as another sync running would.
func cmdHoldLock(ts *testscript.TestScript, neg bool, args []string) {
	if neg || len(args) != 0 {
		ts.Fatalf("usage: holdlock")
	}
	release, err := state.Lock(filepath.Join(ts.Getenv("HOME"), ".local", "state", "squadrn"), 0)
	ts.Check(err)
	ts.Defer(release)
}

// Under -cover each child of this test binary writes its coverage at exit, the meta-data
// first under a temporary name built from the clock alone; on macOS, whose clock counts
// microseconds, two children exiting together pick the same name and one of them fails. A
// directory per child avoids the clash; gatherCoverage moves the results back.
func isolateCoverage() {
	dir := os.Getenv("GOCOVERDIR")
	if dir == "" {
		return
	}
	own := filepath.Join(dir, childCoverPrefix+strconv.Itoa(os.Getpid()))
	if err := os.Mkdir(own, 0o700); err == nil {
		_ = os.Setenv("GOCOVERDIR", own)
	}
}

const childCoverPrefix = "child-"

// gatherCoverage moves the counters of every child into dir. The meta-data of a child is the
// same file the test binary itself writes there at exit, so it is dropped.
func gatherCoverage(t *testing.T, dir string) {
	children, err := filepath.Glob(filepath.Join(dir, childCoverPrefix+"*"))
	if err != nil {
		t.Fatal(err)
	}
	for _, child := range children {
		counters, err := filepath.Glob(filepath.Join(child, "covcounters.*"))
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range counters {
			if err := os.Rename(c, filepath.Join(dir, filepath.Base(c))); err != nil {
				t.Errorf("gather coverage: %v", err)
			}
		}
		if err := os.RemoveAll(child); err != nil {
			t.Errorf("gather coverage: %v", err)
		}
	}
}

func TestVersion_PrintsLdflagsValues(t *testing.T) {
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go toolchain not in PATH")
	}
	bin := filepath.Join(t.TempDir(), "squadrn")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	ldflags := strings.Join([]string{
		"-X " + cliPackage + ".version=1.2.3",
		"-X " + cliPackage + ".commit=abc1234",
		"-X " + cliPackage + ".builtAt=2026-12-04T10:00:00Z",
	}, " ")
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()

	build := exec.CommandContext(ctx, goBin, "build", "-ldflags", ldflags, "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	out, err := exec.CommandContext(ctx, bin, "version").Output()
	if err != nil {
		t.Fatalf("squadrn version: %v", err)
	}

	// A release build outside Homebrew's Cellar came from the install script.
	claude, _ := compat.For("claude")
	codex, _ := compat.For("codex")
	tested := fmt.Sprintf("Tested with Claude Code %s to %s and Codex %s to %s\n", claude.MinVersion, claude.MaxVersion, codex.MinVersion, codex.MaxVersion) +
		fmt.Sprintf("Accepts Claude Code below %s and Codex below %s\n", claude.Ceiling, codex.Ceiling)
	const script = "curl -fsSL https://github.com/hoangthaininh/squadrn-cli/releases/latest/download/install.sh | sh"
	want := "squadrn 1.2.3 (abc1234, built 2026-12-04T10:00:00Z)\n" + tested +
		"Update from the latest channel: " + script + " -s latest\n" +
		"Update from the stable channel: " + script + "\n"
	if string(out) != want {
		t.Fatalf("squadrn version = %q, want %q", out, want)
	}

	// The same binary reached through a link into a Cellar folder updates with brew.
	cellar := filepath.Join(t.TempDir(), "Cellar", "squadrn", "1.2.3", "bin")
	if err := os.MkdirAll(cellar, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(bin, filepath.Join(cellar, filepath.Base(bin))); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(cellar, filepath.Base(bin)), bin); err != nil {
		t.Fatal(err)
	}
	out, err = exec.CommandContext(ctx, bin, "version").Output()
	if err != nil {
		t.Fatalf("squadrn version: %v", err)
	}
	if !strings.HasSuffix(string(out), tested+"Update with: brew upgrade squadrn\n") {
		t.Fatalf("squadrn version from the Cellar = %q", out)
	}
}

// cmdSnapshot writes to file one line for every file and link under $HOME: its path, and
// its mode and content hash or its link target. Folders are not listed: uninstall leaves the
// empty folders squadrn made, as it cannot tell them from the user's. Paths under one of the
// excluded prefixes, relative to $HOME, are left out.
func cmdSnapshot(ts *testscript.TestScript, neg bool, args []string) {
	if neg || len(args) < 1 {
		ts.Fatalf("usage: snapshot file [exclude...]")
	}
	home := ts.Getenv("HOME")
	var b strings.Builder
	err := filepath.WalkDir(home, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(home, path)
		for _, ex := range args[1:] {
			if rel == ex || strings.HasPrefix(rel, ex+string(filepath.Separator)) {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
		}
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			fmt.Fprintf(&b, "%s -> %s\n", rel, target)
		case d.Type().IsRegular():
			data, err := os.ReadFile(path) //nolint:gosec // a file of the script's own HOME
			if err != nil {
				return err
			}
			fi, err := d.Info()
			if err != nil {
				return err
			}
			fmt.Fprintf(&b, "%s %v %x\n", rel, fi.Mode().Perm(), sha256.Sum256(data))
		}
		return nil
	})
	ts.Check(err)
	ts.Check(os.WriteFile(ts.MkAbs(args[0]), []byte(b.String()), 0o600))
}
