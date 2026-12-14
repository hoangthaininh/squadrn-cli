package hook

import (
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/hoangthaininh/squadrn-cli/internal/config"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/workspace"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// GateTypecheck keeps Claude from finishing while the workspace's gate command fails (spec
// "Cấu hình agent theo workspace", the gate command).
const GateTypecheck = "gate-typecheck"

const (
	defaultGateTimeout = 120 * time.Second
	// maxGateRun leaves the hook time to stop the command's process group before Claude Code
	// cancels the hook at the 180 s of hooks.json, which would leave tsc running.
	maxGateRun = 175 * time.Second
	gateGrace  = 2 * time.Second // between SIGTERM and SIGKILL
	gateTail   = 8 << 10         // the end of the output shown to Claude; hook.gate.truncated says 8 KiB
)

// gate is the command the gate runs; argv is nil when there is none.
type gate struct {
	argv    []string
	label   string // the command as shown to Claude
	dir     string
	timeout time.Duration
}

func gateTypecheck(ctx context.Context, in Input, getenv func(string) string) Result {
	if in.StopHookActive || in.Cwd == "" {
		return Result{Exit: ExitAllow} // Claude already went back to work once for the gate
	}
	g, event := findGate(in.Cwd, getenv)
	if g.argv == nil {
		return Result{Exit: ExitAllow, event: event}
	}
	label := msg.Escape(g.label)
	if _, err := exec.LookPath(g.argv[0]); err != nil {
		return Result{Exit: ExitAllow, event: msg.Text("hook.log.gate_missing", map[string]string{"command": label})}
	}
	ctx, cancel := context.WithTimeout(ctx, g.timeout)
	defer cancel()
	code, signal, out, err := runGroup(ctx, g)
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return Result{Exit: ExitAllow, event: msg.Text("hook.log.gate_timeout", map[string]string{"command": label, "timeout": g.timeout.String()})}
	case err != nil || code == 126 || code == 127: // the shell could not start the command
		return Result{Exit: ExitAllow, event: msg.Text("hook.log.gate_missing", map[string]string{"command": label})}
	case code == 0 && signal == "":
		return Result{Exit: ExitAllow}
	}
	reason := msg.Text("hook.gate.failed", map[string]string{"command": label, "code": strconv.Itoa(code), "dir": msg.Escape(g.dir)})
	if signal != "" { // killed by something else than the deadline, such as the OOM killer
		reason = msg.Text("hook.gate.signaled", map[string]string{"command": label, "signal": signal, "dir": msg.Escape(g.dir)})
	}
	if out.total > gateTail {
		reason += " " + msg.Text("hook.gate.truncated", nil)
	}
	if text := out.text(); text != "" {
		reason += "\n\n" + text
	}
	decision, _ := json.Marshal(struct {
		Decision string `json:"decision"`
		Reason   string `json:"reason"`
	}{"block", reason})
	return Result{Exit: ExitAllow, Stdout: string(decision) + "\n"}
}

// findGate picks the gate for dir: the gate.command of the session's workspace, run in dir,
// and nothing else. The hook runs outside Claude Code's sandbox, so it never runs a command
// the repository chooses, such as a package.json script the model can edit (ADR 0029). It
// returns a line to log when it skips the gate.
func findGate(dir string, getenv func(string) string) (gate, string) {
	g := gate{timeout: defaultGateTimeout}
	home, dirs, err := xdg.Session(getenv)
	if err != nil {
		home, dirs = "", xdg.DirsFor("", getenv)
	}
	if c, err := config.Load(filepath.Join(dirs.Config, config.FileName), home); err == nil && c.GateTimeout > 0 {
		g.timeout = c.GateTimeout
	}
	m, err := workspace.Load(dirs, home, getenv, "")
	var missing *msg.Error
	switch {
	case err == nil:
		if ws, ok := sessionWorkspace(m, dir, getenv); ok {
			if ws.Gate.Timeout > 0 {
				g.timeout = ws.Gate.Timeout
			}
			if ws.Gate.Command != "" {
				g.argv, g.label, g.dir = []string{"/bin/sh", "-c", ws.Gate.Command}, ws.Gate.Command, dir
			}
		}
	case errors.As(err, &missing) && (missing.Code == "profile.not_found" || missing.Code == "profile.no_snapshot"):
		// Nothing approved, nothing to run: the gate reads only the snapshot sync approved
		// (ADR 0037), never the profile folder as it is.
	default:
		return g, msg.Text("hook.log.gate_profile", nil)
	}
	g.timeout = min(g.timeout, maxGateRun)
	return g, ""
}

// sessionWorkspace is the session's workspace: SQUADRN_WORKSPACE, set by the shim, else the
// workspace that owns dir.
func sessionWorkspace(m workspace.Machine, dir string, getenv func(string) string) (profile.Workspace, bool) {
	if name := getenv("SQUADRN_WORKSPACE"); name != "" {
		ws, ok := m.Profile.Workspaces[name]
		return ws, ok
	}
	return m.Resolve(dir)
}

// runGroup runs the gate in its own process group with an empty stdin, keeping the end of
// its output. When ctx ends, the group gets SIGTERM, then SIGKILL after gateGrace, so a tsc
// that pnpm started does not outlive the gate (spec "Tiến trình con và tín hiệu").
// A command killed by a signal returns that signal's name.
func runGroup(ctx context.Context, g gate) (int, string, *tailBuffer, error) {
	out := &tailBuffer{}
	cmd := exec.CommandContext(ctx, g.argv[0], g.argv[1:]...) //nolint:gosec // the gate command of the user's profile
	cmd.Dir = g.dir
	cmd.Stdout, cmd.Stderr = out, out
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM) }
	cmd.WaitDelay = gateGrace
	err := cmd.Run()
	if cmd.Process != nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) // whatever of the group is left
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		if status, ok := exit.Sys().(syscall.WaitStatus); ok && status.Signaled() {
			return 0, status.Signal().String(), out, nil
		}
		return exit.ExitCode(), "", out, nil
	}
	if err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		return 0, "", out, err
	}
	return 0, "", out, nil
}

// tailBuffer keeps the last gateTail bytes written to it and counts them all, so a command
// that prints without end costs no more memory than that.
type tailBuffer struct {
	buf   []byte
	total int
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.total += len(p)
	t.buf = append(t.buf, p...)
	if over := len(t.buf) - gateTail; over > 0 {
		t.buf = append(t.buf[:0], t.buf[over:]...)
	}
	return len(p), nil
}

// text is the kept output, starting on a whole character, with every line escaped for the
// terminal that shows it.
func (t *tailBuffer) text() string {
	b := t.buf
	for len(b) > 0 && !utf8.RuneStart(b[0]) {
		b = b[1:]
	}
	lines := strings.Split(string(b), "\n")
	for i, line := range lines {
		lines[i] = msg.Escape(strings.TrimSuffix(line, "\r"))
	}
	return strings.Join(lines, "\n")
}
