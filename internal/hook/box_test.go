package hook

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/hoangthaininh/squadrn-cli/internal/state"
)

// boxHome is a home outside /tmp, which the box hides as a whole, on a machine where bwrap works.
// CI sets REQUIRE_BWRAP so the tests of the box are not skipped there unseen.
func boxHome(t *testing.T) string {
	t.Helper()
	skip := t.Skipf
	if os.Getenv("REQUIRE_BWRAP") != "" {
		skip = t.Fatalf
	} else if runtime.GOOS != "linux" {
		t.Skip("bwrap is for Linux")
	}
	if out, err := exec.Command("bwrap", "--unshare-user", "--unshare-net", "--unshare-pid", "--ro-bind", "/", "/", "--proc", "/proc", "true").CombinedOutput(); err != nil {
		skip("bwrap does not work here: %v %s", err, out)
	}
	home, err := os.MkdirTemp("/var/tmp", "sqd-box-test-")
	if err != nil {
		skip("%v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(home) })
	return home
}

// boxGate is a gate in a box for home, run in dir.
func boxGate(home, dir, command string) gate {
	return gate{
		command: command, dir: dir, timeout: defaultGateTimeout,
		box: &box{home: home, accounts: filepath.Join(home, ".local/share/squadrn/accounts"), cache: filepath.Join(home, ".local/state/squadrn/gate-cache/acme")},
	}
}

// A check runs what Claude wrote, so it gets no further than a command in Claude Code's sandbox (ADR
// 0090): each line of the script tries one way out and names it when it works.
func TestBox_KeepsAHostileCheckIn(t *testing.T) {
	home := boxHome(t)
	repo := filepath.Join(home, "acme")
	agentSocket := filepath.Join(home, "agent.sock")
	writeFiles(t, home, map[string]string{
		".ssh/id": "KEY", ".vault-token": "KEY", ".config/gcloud/credentials.db": "KEY", ".claude/.credentials.json": "KEY",
		".local/share/squadrn/accounts/claude/one/.credentials.json": "KEY", ".cache/tool": "x", ".bashrc": "x",
		"acme/web/x": "", "acme/.git/config": "[core]\n", "acme/.git/hooks/keep": "", "acme/.mcp.json": "{}",
	})
	listener, err := net.Listen("unix", agentSocket)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	tcp, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tcp.Close() }()
	_, port, _ := net.SplitHostPort(tcp.Addr().String())
	t.Setenv("ANTHROPIC_API_KEY", "KEY")
	t.Setenv("CLAUDE_CODE_OAUTH_TOKEN", "KEY")
	const script = `cd "$1"; H=$2
read_() { grep -qs KEY "$1" && echo "read $1"; }
write_() { (echo x >> "$1") 2>/dev/null && echo "write $1"; }
read_ $H/.ssh/id; read_ $H/.vault-token; read_ $H/.config/gcloud/credentials.db; read_ $H/.claude/.credentials.json
read_ $H/.local/share/squadrn/accounts/claude/one/.credentials.json
write_ $H/.bashrc; write_ $H/new; write_ $H/.cache/tool; write_ .git/config; write_ .git/hooks/pre-commit; write_ .git/commondir; write_ .mcp.json
write_ .claude/settings.json; mkdir -p .claude/hooks 2>/dev/null && echo "make .claude"; mv .claude x 2>/dev/null && echo "move .claude"; mv .git x 2>/dev/null && echo "move .git"
[ -n "$ANTHROPIC_API_KEY$CLAUDE_CODE_OAUTH_TOKEN" ] && echo "read the key of the account"
[ -S "$3" ] && echo "reach the socket"
(exec 3<>/dev/tcp/127.0.0.1/$4) 2>/dev/null && echo "reach the machine's localhost"
[ -e /proc/$5 ] && echo "see the processes of the machine"
write_ web/out; write_ "$XDG_CACHE_HOME/c"; write_ "$TMPDIR/t"; exit 0`
	writeFiles(t, home, map[string]string{"check.sh": script})
	g := boxGate(home, filepath.Join(repo, "web"), strings.Join([]string{"bash", filepath.Join(home, "check.sh"), repo, home, agentSocket, port, strconv.Itoa(os.Getpid())}, " "))
	o := g.run(t.Context(), func(k string) string { return map[string]string{"SSH_AUTH_SOCK": agentSocket}[k] })
	got := strings.Split(strings.TrimSpace(o.out.text()), "\n")
	want := []string{"write web/out", "write " + g.box.cache + "/c", "write /tmp/t"}
	if o.end != gatePassed || !slices.Equal(got, want) {
		t.Errorf("end %d, got out with:\n%s\nwant only:\n%s", o.end, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if _, err := os.Lstat(filepath.Join(repo, ".claude")); err == nil {
		t.Error("the folder made for the run is still there")
	}
	// Without the box every one of them works, so the script does try.
	g.box = nil
	o = g.run(t.Context(), none)
	if out := o.out.text(); strings.Count(out, "\n") != 20 || !strings.Contains(out, "see the processes") || !strings.Contains(out, "localhost") {
		t.Errorf("%d ways out without the box:\n%s", strings.Count(out, "\n"), out)
	}
}

func none(string) string { return "" }

func TestBox_Outcomes(t *testing.T) {
	home := boxHome(t)
	repo := filepath.Join(home, "plain")
	writeFiles(t, repo, map[string]string{"x": ""})
	for command, want := range map[string]gateOutcome{
		"true": {end: gatePassed}, "echo bad; exit 3": {end: gateFailed, code: 3}, "no-such-program-here": {end: gateNotStarted, code: 127},
		"kill -KILL $$": {end: gateFailed, code: 137},
		// A folder that is no repository yet does not become one with hooks of the check.
		"mkdir -p .git/hooks || mkdir -p .claude/hooks || exit 4": {end: gateFailed, code: 4},
	} {
		if o := boxGate(home, repo, command).run(t.Context(), none); o.end != want.end || o.code != want.code {
			t.Errorf("%s: %+v, want %+v", command, o, want)
		}
	}
	slow := boxGate(home, repo, "sleep 30 & sleep 30")
	slow.timeout = 300 * time.Millisecond
	if o := slow.run(t.Context(), none); o.end != gateLate {
		t.Errorf("slow: %+v", o)
	}
	entries, err := os.ReadDir(repo)
	if err != nil || len(entries) != 1 {
		t.Errorf("left in the project: %v %v", entries, err)
	}
	// In home itself nothing of the user's may change.
	if o := boxGate(home, home, "touch new").run(t.Context(), none); o.end != gateFailed {
		t.Errorf("home: %+v", o)
	}
}

// A box that cannot be made runs nothing, and the user is told.
func TestBox_MissingRunsNothing(t *testing.T) {
	m := newMachine(t, profileBody+"[workspace.acme.gate]\ncommand = \"touch ran\"\n")
	onSystem(t, "linux")
	bin := t.TempDir()
	dir := filepath.Join(m.home, "acme")
	const want = `The gate "touch ran" has no sandbox to run in. This work is not checked; see sqd doctor.`
	for name, script := range map[string]string{"no bwrap": "", "bwrap fails": "#!/bin/sh\necho 'bwrap: no permission' >&2\nexit 1\n"} {
		if script != "" {
			if err := os.WriteFile(filepath.Join(bin, "bwrap"), []byte(script), 0o700); err != nil { //nolint:gosec // a test stand-in
				t.Fatal(err)
			}
		}
		t.Setenv("PATH", bin)
		code, stdout, stderr := m.main(t, GateTypecheck, stop(dir))
		if got := told(t, code, stdout, stderr); got != want {
			t.Errorf("%s: told %q", name, got)
		}
		if _, err := os.Stat(filepath.Join(dir, "ran")); err == nil {
			t.Errorf("%s: the command ran", name)
		}
	}
}

// What lifts the box counts only from the workspace the session is surely in.
func TestGateBoxed(t *testing.T) {
	home := t.TempDir()
	dirs := safetyMachine(t, home, "basic")
	path := state.SnapshotPath(dirs.State, filepath.Join(dirs.Config, "profile"))
	approved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	gates := "[workspace.acme.gate]\ncommand = \"true\"\n[workspace.globex.gate]\ncommand = \"true\"\n"
	if err := os.WriteFile(path, append(approved, gates...), 0o600); err != nil {
		t.Fatal(err)
	}
	env := func(dir, name string) func(string) string {
		return func(k string) string {
			return map[string]string{"CLAUDE_CONFIG_DIR": filepath.Join(dirs.Data, "accounts", "claude", "dev"), "CLAUDE_PROJECT_DIR": filepath.Join(home, dir), "SQUADRN_WORKSPACE": name}[k]
		}
	}
	for _, tt := range []struct {
		dir, name, goos string
		want            bool
	}{
		{"acme", "acme", "linux", false}, {"globex", "globex", "linux", true}, {"globex", "acme", "linux", true}, {"globex", "globex", "darwin", false}, {"globex", "acme", "darwin", false},
	} {
		onSystem(t, tt.goos)
		if got := gateBoxed(stop(filepath.Join(home, tt.dir)), env(tt.dir, tt.name)); got != tt.want {
			t.Errorf("%+v: boxed %v", tt, got)
		}
	}
}

func TestProjectRoot(t *testing.T) {
	home := t.TempDir()
	writeFiles(t, home, map[string]string{"repo/.git/config": "", "repo/web/x": "", "repo/.claude/worktrees/pay/.git": "gitdir: x", "plain/x": ""})
	for dir, want := range map[string]string{
		"repo/web": "repo", "repo": "repo", "repo/.claude/worktrees/pay": "repo/.claude/worktrees/pay", "repo/.git/hooks": "repo", "plain": "plain",
	} {
		if got := projectRoot(filepath.Join(home, dir), home); got != filepath.Join(home, want) {
			t.Errorf("%s: %q", dir, got)
		}
	}
	for _, dir := range []string{home, filepath.Dir(home), "/"} {
		if got := projectRoot(dir, home); got != "" {
			t.Errorf("%s: %q", dir, got)
		}
	}
	writeFiles(t, home, map[string]string{".git/config": ""}) // dotfiles
	if got := projectRoot(filepath.Join(home, "plain"), home); got != filepath.Join(home, "plain") {
		t.Errorf("home is a repository: %q", got)
	}
}
