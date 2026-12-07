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

func TestGate_ChoosesTheCommandByLockfile(t *testing.T) {
	log := fakeTools(t, "go", "pnpm")
	m := newMachine(t, profileBody)
	repo := filepath.Join(m.home, "other", "repo")
	writeFiles(t, repo, map[string]string{
		"go.mod":              "module x\n",
		"api/main.go":         "package main\n",
		"web/pnpm-lock.yaml":  "",
		"web/package.json":    `{"scripts": {"typecheck": "tsc --noEmit"}}`,
		"web/src/a.ts":        "",
		"docs/pnpm-lock.yaml": "",
		"docs/package.json":   `{"scripts": {"build": "vite build"}}`,
		"both/pnpm-lock.yaml": "",
		"both/package.json":   `{"scripts": {"typecheck": "tsc"}}`,
		"both/go.mod":         "module y\n",
		"bad/pnpm-lock.yaml":  "",
		"bad/package.json":    `{"scripts": ["typecheck"]}`,
	})
	tests := []struct{ dir, want string }{
		{"web", "pnpm typecheck in " + filepath.Join(repo, "web")},
		{"web/src", "pnpm typecheck in " + filepath.Join(repo, "web")},
		{"api", "go vet ./... in " + repo},
		{".", "go vet ./... in " + repo},
		{"both", "pnpm typecheck in " + filepath.Join(repo, "both")},
		{"docs", ""},
		{"bad", ""},
	}
	for _, tt := range tests {
		t.Run(tt.dir, func(t *testing.T) {
			if err := os.Truncate(log, 0); err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			code, stdout, stderr := m.main(t, GateTypecheck, stop(filepath.Join(repo, tt.dir)))
			if r := gateReason(t, code, stdout, stderr); r != "" {
				t.Fatalf("passing gate blocked: %s", r)
			}
			if got := strings.TrimSpace(calls(t, log)); got != tt.want {
				t.Fatalf("ran %q, want %q", got, tt.want)
			}
		})
	}
}

func TestGate_NoLockfileAbove(t *testing.T) {
	log := fakeTools(t, "go", "pnpm")
	m := newMachine(t, profileBody)
	writeFiles(t, m.home, map[string]string{"go.mod": "module home\n"}) // above the stop: never used
	code, stdout, stderr := m.main(t, GateTypecheck, stop(filepath.Join(m.home, "acme", "api")))
	if gateReason(t, code, stdout, stderr) != "" || calls(t, log) != "" {
		t.Fatalf("ran %q", calls(t, log))
	}
}

func TestGate_BlocksWhileTheCommandFails(t *testing.T) {
	fakeTools(t, "go")
	t.Setenv("GATE_EXIT", "1")
	t.Setenv("GATE_OUT", `./main.go:3:2: fmt.Printf format %d has arg "x" of wrong type\n\033[31mred\033[0m\n`)
	m := newMachine(t, profileBody)
	repo := filepath.Join(m.home, "other", "repo")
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
	m := newMachine(t, profileBody)
	repo := filepath.Join(m.home, "other", "repo")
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
	m.env["SQUADRN_LOG_LEVEL"] = "info"
	start := time.Now()
	code, stdout, stderr := m.main(t, GateTypecheck, stop(dir))
	if gateReason(t, code, stdout, stderr) != "" {
		t.Fatal("a gate that timed out blocked")
	}
	if took := time.Since(start); took > 4*time.Second {
		t.Fatalf("took %v", took)
	}
	if !strings.Contains(stderr, "info: gate-typecheck stopped sleep 30 & echo $! > pid; wait after 1s") {
		t.Fatalf("stderr = %q", stderr)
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
	m := newMachine(t, profileBody)
	repo := filepath.Join(m.home, "other", "repo")
	writeFiles(t, repo, map[string]string{"go.mod": "module x\n"})

	active := stop(repo)
	active.StopHookActive = true
	if code, stdout, _ := m.main(t, GateTypecheck, active); code != ExitAllow || stdout != "" {
		t.Errorf("stop_hook_active: exit %d, stdout %q", code, stdout)
	}
	// go is not on PATH: the gate cannot run, so it lets Claude finish.
	t.Setenv("PATH", t.TempDir())
	m.env["SQUADRN_LOG_LEVEL"] = "info"
	code, stdout, stderr := m.main(t, GateTypecheck, stop(repo))
	if code != ExitAllow || stdout != "" || !strings.Contains(stderr, "info: gate-typecheck could not run go vet ./...") {
		t.Errorf("missing program: exit %d, stdout %q, stderr %q", code, stdout, stderr)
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

// Without a profile, as in plugin evals, the gate still picks the command by lockfile.
func TestGate_WorksWithoutAProfile(t *testing.T) {
	log := fakeTools(t, "go")
	home := t.TempDir()
	repo := filepath.Join(home, "repo")
	writeFiles(t, repo, map[string]string{"go.mod": "module x\n"})
	m := machine{home: home, env: map[string]string{"HOME": home, "SQUADRN_HOME": filepath.Join(home, "sq")}}
	code, stdout, stderr := m.main(t, GateTypecheck, stop(repo))
	if gateReason(t, code, stdout, stderr) != "" || !strings.Contains(calls(t, log), "go vet ./... in "+repo) {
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
		g, _ := findGate(dir, m.getenv)
		if g.timeout != tt.want {
			t.Errorf("config %q, workspace %q: timeout %v, want %v", tt.config, tt.workspace, g.timeout, tt.want)
		}
	}
}
