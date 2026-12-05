// Package hook runs the hooks of the core plugin: Claude Code starts
// "squadrn internal hook <name>" with the event as JSON on stdin.
package hook

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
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
}

// Result is what a hook prints and the code it ends with.
type Result struct {
	Exit   int    // ExitAllow or ExitBlock, never 1
	Stdout string // decision JSON, for Stop
	Stderr string // the reason of a block, shown to the user and to Claude
}

// Run runs the hook called name. getenv is the environment of the Claude Code session, which
// hooks inherit.
func Run(_ context.Context, name string, in Input, getenv func(string) string) Result {
	switch name {
	case GuardWorkspace:
		return guardWorkspace(in, getenv)
	default:
		// The core plugin and the binary come from the same version, so a name this binary
		// does not know means a broken install; refusing keeps a guard from going silent.
		return block(msg.New("internal.unexpected", map[string]string{"summary": msg.Text("hook.unknown", map[string]string{"name": name})}))
	}
}

// Main reads the event from stdin, runs the hook and writes its output; it returns the exit
// code. Input that is too large or not JSON lets the event pass: a hook is a safety net, and
// blocking every event after a format change in Claude Code would do more harm.
func Main(ctx context.Context, name string, stdin io.Reader, stdout, stderr io.Writer, getenv func(string) string) int {
	var in Input
	if name == GuardWorkspace { // an unknown name blocks whatever the input
		data, err := io.ReadAll(io.LimitReader(stdin, MaxInput+1))
		if err != nil || len(data) > MaxInput {
			return ExitAllow
		}
		var ok bool
		if in, ok = decode(data); !ok {
			return ExitAllow
		}
	}
	r := Run(ctx, name, in, getenv)
	_, _ = io.WriteString(stdout, r.Stdout)
	_, _ = io.WriteString(stderr, r.Stderr)
	return r.Exit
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
		"cwd": &in.Cwd, "stop_hook_active": &in.StopHookActive,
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
		b.WriteString("  " + msg.Text("hint.run", map[string]string{"command": command}) + note + "\n")
	} else if note != "" {
		b.WriteString("  " + note + "\n")
	}
	return Result{Exit: ExitBlock, Stderr: b.String()}
}
