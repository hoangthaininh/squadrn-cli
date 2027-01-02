package hook

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/hoangthaininh/squadrn-cli/internal/config"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/session"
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

// maxGateTries is how often Claude is sent back for one prompt. Claude Code's own cap of eight starts
// again with every tool call, so it ends no loop in which Claude keeps trying (ADR 0090).
const maxGateTries = 3

// gateOS is runtime.GOOS; tests replace it.
var gateOS = runtime.GOOS

// gate is the command the gate runs, "" when there is none.
type gate struct {
	command string
	dir     string
	timeout time.Duration
	box     *box // nil runs the command with the user's full access
}

// gateTypecheck runs the gate at every stop. Claude goes back to work while it fails, up to
// maxGateTries times, and not for the same failure twice; then Claude may stop and the user is told.
func gateTypecheck(ctx context.Context, in Input, getenv func(string) string) Result {
	if in.Cwd == "" || slices.ContainsFunc(in.BackgroundTasks, func(t BackgroundTask) bool { return t.Type == "subagent" || t.Type == "workflow" }) {
		return Result{Exit: ExitAllow} // not done yet: Claude Code goes on when those end, and stops again
	}
	g, event := findGate(in, getenv)
	if g.command == "" {
		return Result{Exit: ExitAllow, event: event}
	}
	label := msg.Escape(g.command)
	before := gateBefore(in, getenv)
	o := g.run(ctx, getenv)
	switch o.end {
	case gatePassed:
		saveGate(in, getenv, session.Gate{Result: session.GatePassed})
		return Result{Exit: ExitAllow}
	case gateLate:
		saveGate(in, getenv, session.Gate{Result: session.GateNotRun})
		return tell(msg.Text("hook.gate.late", map[string]string{"command": label, "timeout": g.timeout.String()}))
	case gateNotStarted:
		saveGate(in, getenv, session.Gate{Result: session.GateNotRun})
		return tell(msg.Text("hook.gate.not_started", map[string]string{"command": label}))
	case gateNoBox:
		saveGate(in, getenv, session.Gate{Result: session.GateNotRun})
		return tell(msg.Text("hook.gate.no_box", map[string]string{"command": label}))
	}
	failure := o.fingerprint()
	if before.Tries >= maxGateTries || before.Tries > 0 && before.Failure == failure {
		saveGate(in, getenv, session.Gate{Result: session.GateFailed})
		if before.Tries == 1 {
			return tell(msg.Text("hook.gate.still_once", map[string]string{"command": label}))
		}
		return tell(msg.Text("hook.gate.still", map[string]string{"command": label, "count": strconv.Itoa(before.Tries)}))
	}
	saveGate(in, getenv, session.Gate{Tries: before.Tries + 1, Failure: failure})
	reason := msg.Text("hook.gate.failed", map[string]string{"command": label, "code": strconv.Itoa(o.code), "dir": msg.Escape(g.dir)})
	if o.signal != "" { // killed by something else than the deadline, such as the OOM killer
		reason = msg.Text("hook.gate.signaled", map[string]string{"command": label, "signal": o.signal, "dir": msg.Escape(g.dir)})
	}
	if o.out.total > gateTail {
		reason += " " + msg.Text("hook.gate.truncated", nil)
	}
	if text := o.out.text(); text != "" {
		reason += "\n\n" + text
	}
	decision, _ := json.Marshal(struct {
		Decision string `json:"decision"`
		Reason   string `json:"reason"`
	}{"block", reason})
	return Result{Exit: ExitAllow, Stdout: string(decision) + "\n"}
}

// tell lets Claude stop and shows text to the user (Claude Code docs, Hooks, "JSON output").
func tell(text string) Result {
	out, _ := json.Marshal(struct {
		SystemMessage string `json:"systemMessage"`
	}{text})
	return Result{Exit: ExitAllow, Stdout: string(out) + "\n"}
}

// gateBefore is what the gate knows of this turn from the stops before. Without stop_hook_active this
// is the first. Without a record nobody counts, so a turn that was sent back once may end.
func gateBefore(in Input, getenv func(string) string) session.Gate {
	if !in.StopHookActive {
		return session.Gate{}
	}
	if store, ok := sessionStore(getenv); ok {
		if s, stored, err := store.Load(in.SessionID); err == nil && stored {
			return s.Gate
		}
	}
	return session.Gate{Tries: maxGateTries}
}

// saveGate keeps g in the session's record, for the next stop and sqd ps.
func saveGate(in Input, getenv func(string) string, g session.Gate) {
	store, ok := sessionStore(getenv)
	if !ok {
		return
	}
	_ = store.Update(in.SessionID, func(s session.Session, stored bool) (session.Session, bool) {
		if !stored || s.Gate == g {
			return s, false
		}
		s.Gate = g
		return s, true
	})
}

func sessionStore(getenv func(string) string) (session.Store, bool) {
	_, dirs, err := xdg.Session(getenv)
	if err != nil {
		return session.Store{}, false
	}
	return session.NewStore(dirs.State), true
}

// findGate picks the gate for the session: the gate.command of its workspace, run in its folder,
// and nothing else: the repository never chooses the command (ADR 0029). It returns a line to log when
// it skips the gate.
func findGate(in Input, getenv func(string) string) (gate, string) {
	dir := in.Cwd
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
				g.command, g.dir = ws.Gate.Command, dir
				if gateBoxed(in, getenv) {
					g.box = &box{
						home: canonical(home), accounts: filepath.Join(dirs.Data, "accounts"),
						cache: filepath.Join(dirs.State, "gate-cache", ws.Name),
					}
				}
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

// gateBoxed reports whether the gate runs in a box. What lifts the box counts only from the workspace
// the session is surely in: a repository can set SQUADRN_WORKSPACE.
func gateBoxed(in Input, getenv func(string) string) bool {
	ws, ok := approvedWorkspace(in, getenv)
	if !ok {
		return gateOS == "linux"
	}
	return ws.GateBoxed(gateOS)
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

// How a run of the gate ended.
const (
	gatePassed = iota
	gateFailed
	gateLate       // it took longer than its timeout
	gateNotStarted // the shell could not start the command
	gateNoBox      // the box could not be made
)

type gateOutcome struct {
	end    int
	code   int
	signal string // the name of the signal that killed the command
	out    *tailBuffer
}

// fingerprint tells two failures apart but for their numbers: durations, line numbers and the names of
// temporary folders change between runs of the same failure.
func (o gateOutcome) fingerprint() string {
	text := strings.Map(func(r rune) rune {
		if unicode.IsDigit(r) {
			return -1
		}
		return r
	}, string(o.out.buf))
	sum := sha256.Sum256([]byte(strconv.Itoa(o.code) + o.signal + "\x00" + text))
	return hex.EncodeToString(sum[:8])
}

// run runs the gate in its own process group with an empty stdin, keeping the end of its output.
// When the timeout ends, the group gets SIGTERM, then SIGKILL after gateGrace, so a tsc that pnpm
// started does not outlive the gate (spec "Tiến trình con và tín hiệu").
func (g gate) run(ctx context.Context, getenv func(string) string) gateOutcome {
	ctx, cancel := context.WithTimeout(ctx, g.timeout)
	defer cancel()
	argv := []string{"/bin/sh", "-c", g.command}
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...) //nolint:gosec // the gate command of the user's profile
	done := func() bool { return true }
	if g.box != nil {
		var err error
		if cmd, done, err = g.box.command(ctx, argv, g.dir, getenv); err != nil {
			return gateOutcome{end: gateNoBox}
		}
	}
	o := gateOutcome{out: &tailBuffer{}}
	cmd.Dir = g.dir
	cmd.Stdout, cmd.Stderr = o.out, o.out
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM) }
	cmd.WaitDelay = gateGrace
	err := cmd.Run()
	if cmd.Process != nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) // whatever of the group is left
	}
	started := done()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		err = nil
		if status, ok := exit.Sys().(syscall.WaitStatus); ok && status.Signaled() {
			o.signal, started = status.Signal().String(), true
		} else {
			o.code = exit.ExitCode()
		}
	}
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		o.end = gateLate
	case !started:
		o.end = gateNoBox
	case err != nil && !errors.Is(err, exec.ErrWaitDelay), o.code == 126, o.code == 127:
		o.end = gateNotStarted
	case o.code != 0 || o.signal != "":
		o.end = gateFailed
	}
	return o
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
