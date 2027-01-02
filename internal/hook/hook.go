// Package hook runs the hooks of the core plugin and of Codex accounts: the agent starts
// "squadrn internal hook <name>" with the event as JSON on stdin.
package hook

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
)

// MaxInput bounds what a hook reads from stdin; the input is written under the model's
// influence and is not trusted.
const MaxInput = 1 << 20

// Exit codes: Claude Code blocks on 2 and shows stderr; any other code lets the event pass,
// so a hook never ends with 1.
const (
	ExitAllow = 0
	ExitBlock = 2
)

// Input is the JSON Claude Code sends on stdin.
type Input struct {
	HookEventName  string         `json:"hook_event_name"`
	ToolName       string         `json:"tool_name"`
	ToolInput      map[string]any `json:"tool_input"`
	Cwd            string         `json:"cwd"`
	StopHookActive bool           `json:"stop_hook_active"`
	Error          string         `json:"error"` // the error type of StopFailure
	SessionID      string         `json:"session_id"`
	TranscriptPath string         `json:"transcript_path"`
	// NotificationType is the type of a Notification event, such as permission_prompt.
	NotificationType string `json:"notification_type"`
	Source           string `json:"source"` // how the session started, for SessionStart
	// BackgroundTasks still run when the turn ends, for Stop.
	BackgroundTasks []BackgroundTask `json:"background_tasks"`
	AgentID         string           `json:"agent_id"`      // the subagent the event fired in, if any
	SessionTitle    string           `json:"session_title"` // the name set with --name or /rename, on SessionStart and UserPromptSubmit
}

// BackgroundTask is something Claude started that runs on by itself.
type BackgroundTask struct {
	Type string `json:"type"` // such as shell, subagent or workflow
}

// Result is what a hook prints and the code it ends with.
type Result struct {
	Exit   int    // ExitAllow or ExitBlock, never 1
	Stdout string // decision JSON, for Stop and for a command guard-bash leaves to the user
	Stderr string // the reason of a block, shown to the user and to Claude
	event  string // a line worth logging at info, when the hook lets it pass
}

// deadlines are the hard limits of each hook, apart from Claude Code's own timeout (spec
// "Đầu vào đối kháng"); the gate takes its own from the workspace.
var deadlines = map[string]time.Duration{
	GuardWorkspace: 5 * time.Second,
	GuardBash:      guardDeadline,
	NotifyLimit:    5 * time.Second,
	TrackSession:   5 * time.Second,
	TrackCodex:     5 * time.Second,
	NotePeers:      5 * time.Second,
}

// onPanic is what a hook does if it panics: the guards of risky actions fail open, the guard
// of identity fails closed, as for their other errors.
var onPanic = map[string]int{
	GuardWorkspace: ExitBlock,
	GuardBash:      ExitAllow,
	GateTypecheck:  ExitAllow,
	NotifyLimit:    ExitAllow,
	TrackSession:   ExitAllow,
	TrackCodex:     ExitAllow,
	NotePeers:      ExitAllow,
}

// Run runs the hook called name. getenv is the environment of the Claude Code session, which
// hooks inherit.
func Run(ctx context.Context, name string, in Input, getenv func(string) string) Result {
	switch name {
	case GuardWorkspace:
		check := checkWorkspace // read before the goroutine starts
		return withDeadline(ctx, GuardWorkspace, func() Result { return check(in, getenv) })
	case GuardBash:
		return guardBashAt(ctx, in, getenv)
	case GateTypecheck:
		return gateTypecheck(ctx, in, getenv)
	case NotifyLimit:
		return notifyLimit(in, getenv)
	case TrackSession:
		return trackSession(in, profile.AgentClaude, getenv)
	case TrackCodex:
		return trackSession(in, profile.AgentCodex, getenv)
	case NotePeers:
		return Result{Exit: ExitAllow, Stdout: msg.Text("hook.peers.scope", nil) + "\n" + msg.Text("hook.peers.how", nil) + "\n" +
			msg.Text("hook.peers.address", nil) + "\n"}
	default:
		// The core plugin and the binary come from the same version, so a name this binary
		// does not know means a broken install; refusing keeps a guard from going silent.
		return block(msg.New("internal.unexpected", map[string]string{"summary": msg.Text("hook.unknown", map[string]string{"name": name})}))
	}
}

// Main reads the event from stdin, runs the hook and writes its output; it returns the exit
// code. Input that is not JSON, or too large for any hook but guard-bash, is handled as a
// panic is: the guards of risky actions let the event pass, guard-workspace, which fails
// closed, blocks it. guard-bash blocks input too large to read, as it blocks a long command.
func Main(ctx context.Context, name string, stdin io.Reader, stdout, stderr io.Writer, getenv func(string) string) (code int) {
	var in Input
	if _, known := onPanic[name]; known { // an unknown name blocks whatever the input
		data, err := io.ReadAll(io.LimitReader(stdin, MaxInput+1))
		if err == nil && len(data) > MaxInput && name == GuardBash {
			// Too large to check is not unreadable: guard-bash blocks a command too long to
			// check, so a padded one must not pass by growing past the read limit (ADR 0036).
			r := blockBash(msg.Text("hook.bash.too_large", nil))
			_, _ = io.WriteString(stderr, r.Stderr)
			return r.Exit
		}
		ok := false
		if err == nil && len(data) <= MaxInput {
			in, ok = decode(data)
		}
		if !ok {
			return unreadable(name, stderr)
		}
		if d, ok := deadlines[name]; ok {
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(ctx, d)
			defer cancel()
		}
		defer func() {
			if recover() != nil {
				code = onPanic[name]
				if code == ExitBlock {
					_, _ = io.WriteString(stderr, panicked(name).Stderr)
				}
			}
		}()
	}
	r := Run(ctx, name, in, getenv)
	_, _ = io.WriteString(stdout, r.Stdout)
	_, _ = io.WriteString(stderr, r.Stderr)
	if r.event != "" && logsInfo(getenv) {
		_, _ = io.WriteString(stderr, msg.Text("hook.log.line", map[string]string{"line": r.event})+"\n")
	}
	return r.Exit
}

// unreadable is the exit code for input a hook cannot read, by its onPanic policy; a block
// says why.
func unreadable(name string, stderr io.Writer) int {
	code := onPanic[name]
	if code == ExitBlock {
		r := block(msg.New("internal.unexpected", map[string]string{"summary": msg.Text("hook.bad_input", map[string]string{"name": name})}))
		_, _ = io.WriteString(stderr, r.Stderr)
	}
	return code
}

// withDeadline runs a hook that fails closed and watches no context itself: past the
// deadline it blocks, and a panic blocks with a reason too.
func withDeadline(ctx context.Context, name string, hook func() Result) Result {
	done := make(chan Result, 1)
	go func() {
		defer func() {
			if recover() != nil {
				done <- panicked(name)
			}
		}()
		done <- hook()
	}()
	select {
	case r := <-done:
		return r
	case <-ctx.Done():
		return block(msg.New("internal.unexpected", map[string]string{"summary": msg.Text("hook.too_slow", map[string]string{"name": name})}))
	}
}

func panicked(name string) Result {
	return block(msg.New("internal.unexpected", map[string]string{"summary": msg.Text("hook.panic", map[string]string{"name": name})}))
}

// logsInfo reports whether SQUADRN_LOG_LEVEL shows info lines; the default is warn.
func logsInfo(getenv func(string) string) bool {
	level := getenv("SQUADRN_LOG_LEVEL")
	return level == "info" || level == "debug"
}

// decode reads the event field by field, so a field of an unexpected type, perhaps one the
// hook does not use, leaves only that field empty instead of skipping the check.
func decode(data []byte) (Input, bool) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil || fields == nil {
		return Input{}, false
	}
	var in Input
	for key, dst := range map[string]any{
		"hook_event_name": &in.HookEventName, "tool_name": &in.ToolName, "tool_input": &in.ToolInput,
		"cwd": &in.Cwd, "stop_hook_active": &in.StopHookActive, "error": &in.Error,
		"session_id": &in.SessionID, "transcript_path": &in.TranscriptPath, "notification_type": &in.NotificationType,
		"source": &in.Source, "agent_id": &in.AgentID, "background_tasks": &in.BackgroundTasks, "session_title": &in.SessionTitle,
	} {
		if raw, ok := fields[key]; ok {
			_ = json.Unmarshal(raw, dst) // a mismatched field stays at its zero value
		}
	}
	return in, true
}

// block renders err as the reason of a block: what happened, why, and what to run.
func block(err error) Result {
	var e *msg.Error
	if !errors.As(err, &e) {
		e = msg.New("internal.unexpected", map[string]string{"summary": err.Error()})
	}
	what, why, _ := msg.Render(e)
	command, note := msg.RunParts(e)
	var b strings.Builder
	b.WriteString(msg.Text("error.label", nil) + " " + what + "\n")
	if why != "" {
		b.WriteString("  " + why + "\n")
	}
	if command != "" {
		b.WriteString("  " + msg.Text("hint.run", nil) + " " + command + note + "\n")
	} else if note != "" {
		b.WriteString("  " + note + "\n")
	}
	return Result{Exit: ExitBlock, Stderr: b.String()}
}
