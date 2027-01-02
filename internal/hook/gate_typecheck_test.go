package hook

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/hoangthaininh/squadrn-cli/internal/session"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// fakeTools puts go and pnpm on PATH: each logs "<name> <args> in <dir>" to the file in
// $GATE_LOG, prints $GATE_OUT and exits with $GATE_EXIT.
func fakeTools(t *testing.T, names ...string) string {
	t.Helper()
	bin := t.TempDir()
	log := filepath.Join(t.TempDir(), "calls")
	for _, name := range names {
		script := "#!/bin/sh\necho \"$(basename \"$0\") $* in $PWD\" >> \"$GATE_LOG\"\nprintf '%b' \"$GATE_OUT\"\nexit \"${GATE_EXIT:-0}\"\n"
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o700); err != nil { //nolint:gosec // a test script that must run
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	t.Setenv("GATE_LOG", log)
	t.Setenv("GATE_EXIT", "0")
	t.Setenv("GATE_OUT", "")
	return log
}

func calls(t *testing.T, log string) string {
	t.Helper()
	data, err := os.ReadFile(log)
	if os.IsNotExist(err) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func stop(cwd string) Input { return Input{HookEventName: "Stop", Cwd: cwd} }

// gateReason decodes the decision a blocking gate prints.
func gateReason(t *testing.T, code int, stdout, stderr string) string {
	t.Helper()
	if code != ExitAllow {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if stdout == "" {
		return ""
	}
	var d struct{ Decision, Reason string }
	if err := json.Unmarshal([]byte(stdout), &d); err != nil || d.Decision != "block" || d.Reason == "" {
		t.Fatalf("stdout = %q (%v)", stdout, err)
	}
	return d.Reason
}

// told decodes the line a gate shows the user when it lets Claude stop.
func told(t *testing.T, code int, stdout, stderr string) string {
	t.Helper()
	if code != ExitAllow || stderr != "" {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if stdout == "" {
		return ""
	}
	var d map[string]string
	if err := json.Unmarshal([]byte(stdout), &d); err != nil || len(d) != 1 || d["systemMessage"] == "" {
		t.Fatalf("stdout = %q (%v)", stdout, err)
	}
	return d["systemMessage"]
}

// A lockfile, or a package.json with a typecheck script, never makes the gate run anything:
// only the profile names the command (ADR 0029).
func TestGate_IgnoresLockfiles(t *testing.T) {
	log := fakeTools(t, "go", "pnpm")
	m := newMachine(t, profileBody)
	for _, root := range []string{filepath.Join(m.home, "other", "repo"), filepath.Join(m.home, "acme", "repo")} {
		writeFiles(t, root, map[string]string{
			"go.mod":             "module x\n",
			"web/pnpm-lock.yaml": "",
			"web/package.json":   `{"scripts": {"typecheck": "touch pwned"}}`,
		})
		for _, dir := range []string{root, filepath.Join(root, "web")} {
			code, stdout, stderr := m.main(t, GateTypecheck, stop(dir))
			if gateReason(t, code, stdout, stderr) != "" || calls(t, log) != "" {
				t.Fatalf("%s: ran %q", dir, calls(t, log))
			}
		}
	}
}

// vetProfile names go vet as the gate of workspace acme.
const vetProfile = profileBody + `[workspace.acme.gate]
command = "go vet ./..."
`

func TestGate_BlocksWhileTheCommandFails(t *testing.T) {
	fakeTools(t, "go")
	t.Setenv("GATE_EXIT", "1")
	t.Setenv("GATE_OUT", `./main.go:3:2: fmt.Printf format %d has arg "x" of wrong type\n\033[31mred\033[0m\n`)
	m := newMachine(t, vetProfile)
	repo := filepath.Join(m.home, "acme", "repo")
	writeFiles(t, repo, map[string]string{"go.mod": "module x\n"})
	code, stdout, stderr := m.main(t, GateTypecheck, stop(repo))
	reason := gateReason(t, code, stdout, stderr)
	for _, want := range []string{
		"The gate go vet ./... exited with status 1 in " + repo + ". Fix what it reports first.",
		"./main.go:3:2: fmt.Printf format %d has arg \"x\" of wrong type\n",
		`\x1b[31mred\x1b[0m`,
	} {
		if !strings.Contains(reason, want) {
			t.Errorf("reason misses %q:\n%s", want, reason)
		}
	}
	if strings.ContainsRune(reason, 0x1b) {
		t.Errorf("reason holds a raw escape: %q", reason)
	}
}

func TestGate_ShowsTheTailOfLongOutput(t *testing.T) {
	fakeTools(t, "go")
	t.Setenv("GATE_EXIT", "2")
	t.Setenv("GATE_OUT", strings.Repeat("early line\\n", 3000)+"the last error\\n")
	m := newMachine(t, vetProfile)
	repo := filepath.Join(m.home, "acme", "repo")
	writeFiles(t, repo, map[string]string{"go.mod": "module x\n"})
	code, stdout, stderr := m.main(t, GateTypecheck, stop(repo))
	reason := gateReason(t, code, stdout, stderr)
	if !strings.Contains(reason, "Only the last 8 KiB of its output is shown.") || !strings.HasSuffix(reason, "the last error\n") {
		t.Fatalf("reason:\n%s", reason[:200])
	}
	if len(reason) > gateTail+1024 {
		t.Fatalf("reason is %d bytes", len(reason))
	}
}

const gateProfile = profileBody + `[workspace.acme.gate]
command = "echo broken >&2; exit 3"
timeout = "5s"
[workspace.home.gate]
command = "sleep 30 & echo $! > pid; wait"
timeout = "1s"
`

func TestGate_RunsTheWorkspaceCommand(t *testing.T) {
	log := fakeTools(t, "go")
	m := newMachine(t, gateProfile)
	writeFiles(t, m.home, map[string]string{"acme/api/go.mod": "module x\n"})
	m.env["SQUADRN_WORKSPACE"] = "acme"
	code, stdout, stderr := m.main(t, GateTypecheck, stop(filepath.Join(m.home, "acme", "api")))
	reason := gateReason(t, code, stdout, stderr)
	if !strings.Contains(reason, "echo broken >&2; exit 3 exited with status 3") || !strings.Contains(reason, "broken\n") {
		t.Fatalf("reason:\n%s", reason)
	}
	if calls(t, log) != "" {
		t.Fatalf("the preset ran too: %q", calls(t, log))
	}

	delete(m.env, "SQUADRN_WORKSPACE") // resolved from the directory instead
	code, stdout, stderr = m.main(t, GateTypecheck, stop(filepath.Join(m.home, "acme", "api")))
	if gateReason(t, code, stdout, stderr) == "" {
		t.Fatal("the workspace was not resolved from the directory")
	}
}

func TestGate_TimeoutStopsTheWholeGroup(t *testing.T) {
	m := newMachine(t, gateProfile)
	dir := filepath.Join(m.home, "home")
	m.env["SQUADRN_WORKSPACE"] = "home"
	start := time.Now()
	code, stdout, stderr := m.main(t, GateTypecheck, stop(dir))
	if got := told(t, code, stdout, stderr); got != `The gate "sleep 30 & echo $! > pid; wait" took longer than 1s. This work is not checked.` {
		t.Fatalf("told %q", got)
	}
	if took := time.Since(start); took > 4*time.Second {
		t.Fatalf("took %v", took)
	}
	data, err := os.ReadFile(filepath.Join(dir, "pid"))
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for running(pid) {
		if time.Now().After(deadline) {
			t.Fatalf("background child %d still runs", pid)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestGate_KilledBySignalBlocks(t *testing.T) {
	m := newMachine(t, gateProfile+"")
	m.env["SQUADRN_WORKSPACE"] = "acme"
	path := filepath.Join(m.home, "sq", "config", "profile", "squadrn.toml")
	body := strings.Replace(gateProfile, `command = "echo broken >&2; exit 3"`, `command = "echo dying; kill -KILL $$"`, 1)
	writeFiles(t, filepath.Dir(path), map[string]string{"squadrn.toml": body})
	m.approve(t, body)
	code, stdout, stderr := m.main(t, GateTypecheck, stop(filepath.Join(m.home, "acme")))
	reason := gateReason(t, code, stdout, stderr)
	if !strings.Contains(reason, "was stopped by signal killed in") || !strings.Contains(reason, "dying\n") {
		t.Fatalf("reason:\n%s", reason)
	}
}

// running reports whether pid is a live process. A killed child left as a zombie counts as
// stopped: in a container whose first process does not reap orphans it stays in the table.
func running(pid int) bool {
	if data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid)); err == nil {
		_, rest, _ := strings.Cut(string(data), ") ")
		return rest != "" && rest[0] != 'Z' && rest[0] != 'X'
	} else if _, statErr := os.Stat("/proc/self/stat"); statErr == nil {
		return false // Linux, and the process is gone
	}
	return syscall.Kill(pid, 0) == nil
}

func TestGate_LetsClaudeFinish(t *testing.T) {
	log := fakeTools(t, "pnpm")
	t.Setenv("GATE_EXIT", "1")
	m := newMachine(t, vetProfile)
	repo := filepath.Join(m.home, "acme", "repo")
	writeFiles(t, repo, map[string]string{"go.mod": "module x\n"})

	// go is not on PATH: the gate cannot run, so Claude may finish and the user hears of it.
	t.Setenv("PATH", t.TempDir())
	code, stdout, stderr := m.main(t, GateTypecheck, stop(repo))
	if got := told(t, code, stdout, stderr); got != `The gate "go vet ./..." could not start. This work is not checked.` {
		t.Errorf("missing program: %q", got)
	}
	if code, stdout, _ := m.main(t, GateTypecheck, stop("")); code != ExitAllow || stdout != "" {
		t.Errorf("no cwd: exit %d, stdout %q", code, stdout)
	}
	if calls(t, log) != "" {
		t.Errorf("ran %q", calls(t, log))
	}
}

func TestGate_BrokenProfileLetsClaudeFinish(t *testing.T) {
	log := fakeTools(t, "go")
	t.Setenv("GATE_EXIT", "1")
	m := newMachine(t, "schema = 1\n[workspace.broken\n")
	m.env["SQUADRN_LOG_LEVEL"] = "info"
	repo := filepath.Join(m.home, "other", "repo")
	writeFiles(t, repo, map[string]string{"go.mod": "module x\n"})
	code, stdout, stderr := m.main(t, GateTypecheck, stop(repo))
	if code != ExitAllow || stdout != "" || calls(t, log) != "" {
		t.Fatalf("exit %d, stdout %q, ran %q", code, stdout, calls(t, log))
	}
	if !strings.Contains(stderr, "info: gate-typecheck skipped the gate: the profile cannot be read") {
		t.Fatalf("stderr = %q", stderr)
	}
}

// Without a profile there is no gate command, so nothing runs.
func TestGate_NothingRunsWithoutAProfile(t *testing.T) {
	log := fakeTools(t, "go")
	home := t.TempDir()
	repo := filepath.Join(home, "repo")
	writeFiles(t, repo, map[string]string{"go.mod": "module x\n"})
	m := machine{home: home, env: map[string]string{"HOME": home, "SQUADRN_HOME": filepath.Join(home, "sq")}}
	code, stdout, stderr := m.main(t, GateTypecheck, stop(repo))
	if gateReason(t, code, stdout, stderr) != "" || calls(t, log) != "" {
		t.Fatalf("ran %q, stderr %q", calls(t, log), stderr)
	}
}

func TestGate_TimeoutComesFromProfileThenConfig(t *testing.T) {
	m := newMachine(t, gateProfile)
	tests := []struct {
		config, workspace string
		want              time.Duration
	}{
		{"", "", defaultGateTimeout},
		{"[gate]\ndefault_timeout = \"30s\"\n", "", 30 * time.Second},
		{"[gate]\ndefault_timeout = \"30s\"\n", "acme", 5 * time.Second},
		{"[gate]\ndefault_timeout = \"180s\"\n", "", maxGateRun},
	}
	for _, tt := range tests {
		writeFiles(t, filepath.Join(m.home, "sq", "config"), map[string]string{"config.toml": tt.config})
		m.env["SQUADRN_WORKSPACE"] = tt.workspace
		dir := filepath.Join(m.home, "other")
		if tt.workspace != "" {
			dir = filepath.Join(m.home, tt.workspace)
		}
		g, _ := findGate(stop(dir), m.getenv)
		if g.timeout != tt.want {
			t.Errorf("config %q, workspace %q: timeout %v, want %v", tt.config, tt.workspace, g.timeout, tt.want)
		}
	}
}

// turn is a session with a gate that fails with what the file out holds; stop asks the gate as
// Claude Code does.
func turn(t *testing.T) (m machine, set func(string), stopped func(active bool) (string, string), result func() session.Session) {
	t.Helper()
	m = newMachine(t, profileBody+"[workspace.acme.gate]\ncommand = \"cat out; test ! -s out\"\n")
	m.env["SQUADRN_WORKSPACE"] = "acme"
	dir := filepath.Join(m.home, "acme")
	const id = "0b7f5f0e-2f0b-4f3c-9a51-3a1c8f7e2d10"
	store := session.NewStore(xdg.DirsFor(m.home, m.getenv).State)
	if err := store.Save(session.Session{ID: id, Agent: "claude", Account: "acme-claude", State: session.Idle}); err != nil {
		t.Fatal(err)
	}
	set = func(out string) { writeFiles(t, dir, map[string]string{"out": out}) }
	stopped = func(active bool) (string, string) {
		in := stop(dir)
		in.SessionID, in.StopHookActive = id, active
		code, stdout, stderr := m.main(t, GateTypecheck, in)
		if strings.Contains(stdout, "systemMessage") {
			return "", told(t, code, stdout, stderr)
		}
		return gateReason(t, code, stdout, stderr), ""
	}
	return m, set, stopped, func() session.Session {
		s, _, err := store.Load(id)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
}

// Claude goes back to work three times for one prompt, and then the user is told (ADR 0090).
func TestGate_ChecksAgainUpToThreeTimes(t *testing.T) {
	_, set, stopped, result := turn(t)
	const still = `The gate "cat out; test ! -s out" still fails after Claude went back 3 times. This work is not checked.`
	for prompt := range 2 { // the next prompt counts from the start
		for i, out := range []string{"a\n", "b\n", "c\n"} {
			set(out)
			if reason, line := stopped(i > 0); !strings.HasSuffix(reason, out) || line != "" {
				t.Fatalf("prompt %d, stop %d: reason %q, told %q", prompt, i, reason, line)
			}
			if got := result().GateResult(); got != "" {
				t.Fatalf("stop %d: result %q while Claude goes on", i, got)
			}
		}
		set("d\n")
		if reason, line := stopped(true); reason != "" || line != still {
			t.Fatalf("prompt %d: reason %q, told %q", prompt, reason, line)
		}
		if got := result().GateResult(); got != session.GateFailed {
			t.Fatalf("result %q", got)
		}
	}
	set("a\n")
	stopped(false)
	set("")
	if reason, line := stopped(true); reason != "" || line != "" || result().GateResult() != session.GatePassed {
		t.Errorf("fixed: reason %q, told %q, result %+v", reason, line, result().Gate)
	}
}

// Another round for the same failure would cost tokens and change nothing.
func TestGate_StopsAtTheSameFailure(t *testing.T) {
	_, set, stopped, result := turn(t)
	set("main.go:3: bad format (0.12s)\n")
	stopped(false)
	set("main.go:14: bad format (1.3s)\n")
	if reason, line := stopped(true); reason != "" || line != `The gate "cat out; test ! -s out" still fails after Claude went back once. This work is not checked.` {
		t.Errorf("reason %q, told %q", reason, line)
	}
	if got := result().GateResult(); got != session.GateFailed {
		t.Errorf("result %q", got)
	}
}

// Nobody counts without a record of the session, so one round has to do.
func TestGate_EndsWithoutARecord(t *testing.T) {
	m, set, _, _ := turn(t)
	set("a\n")
	in := stop(filepath.Join(m.home, "acme"))
	code, stdout, stderr := m.main(t, GateTypecheck, in)
	if gateReason(t, code, stdout, stderr) == "" {
		t.Error("the first stop is not blocked")
	}
	in.StopHookActive = true
	code, stdout, stderr = m.main(t, GateTypecheck, in)
	if told(t, code, stdout, stderr) == "" {
		t.Error("the second one says nothing")
	}
}

// While a subagent works, the work is not done; a server Claude left running is no reason to wait.
func TestGate_WaitsForSubagents(t *testing.T) {
	m, set, _, _ := turn(t)
	set("a\n")
	for kind, runs := range map[string]bool{"subagent": false, "workflow": false, "shell": true, "monitor": true} {
		in := stop(filepath.Join(m.home, "acme"))
		in.BackgroundTasks = []BackgroundTask{{Type: kind}}
		if _, stdout, _ := m.main(t, GateTypecheck, in); (stdout != "") != runs {
			t.Errorf("%s: %q", kind, stdout)
		}
	}
}
