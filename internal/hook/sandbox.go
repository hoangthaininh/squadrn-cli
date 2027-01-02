package hook

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/hoangthaininh/squadrn-cli/internal/compat"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
)

// leavesSandbox reports whether the command asks to run outside Claude Code's sandbox.
func leavesSandbox(in Input) bool {
	switch v := in.ToolInput["dangerouslyDisableSandbox"].(type) {
	case bool:
		return v
	case string:
		return strings.EqualFold(v, "true")
	}
	return false
}

// askOutside answers for a command that asks to leave the sandbox and that a toolchain preset
// allows: the preset spares the question in the sandbox only, and Claude can edit what such a
// command runs, so a person decides (ADR 0088). Any other command is left to Claude Code, which
// asks or has its classifier decide.
func askOutside(ctx context.Context, in Input, getenv func(string) string) Result {
	allow := Result{Exit: ExitAllow}
	if !leavesSandbox(in) {
		return allow
	}
	names := compat.ToolchainNames() // in doubt about the workspace, every preset may be its own
	if ws, ok := approvedWorkspace(in, getenv); ok {
		if ws.SafetyLevel() != profile.SafetyFull {
			return allow // no sandbox of squadrn's to leave
		}
		names = ws.Agent.Toolchains
	}
	command, _ := in.ToolInput["command"].(string)
	c := &checker{secretsOnly: true, allowed: presets(names)}
	if len(c.allowed) == 0 || command == "" || !runChecker(ctx, c, command) || c.found == "" {
		return allow
	}
	return ask(msg.Text("hook.bash.leaves_sandbox", map[string]string{"command": c.found}))
}

// ask leaves a command to the person at the terminal, who sees reason with the question. In a
// script nobody can answer: Claude Code refuses it then, and Claude reads the reason.
func ask(reason string) Result {
	out, err := json.Marshal(map[string]any{"hookSpecificOutput": map[string]string{
		"hookEventName": "PreToolUse", "permissionDecision": "ask", "permissionDecisionReason": msg.Escape(reason),
	}})
	if err != nil {
		return Result{Exit: ExitAllow}
	}
	return Result{Exit: ExitAllow, Stdout: string(out) + "\n"}
}

// presets are the commands the toolchains named let run without asking, each as its words: npm
// test for the rule Bash(npm test *).
func presets(names []string) [][]string {
	var out [][]string
	for _, name := range names {
		tc, _ := compat.ToolchainNamed(name)
		for _, rule := range tc.Allow {
			if command, ok := strings.CutPrefix(rule, "Bash("); ok {
				out = append(out, strings.Fields(strings.TrimSuffix(strings.TrimSuffix(command, ")"), "*")))
			}
		}
	}
	return out
}

// preset is the command of allowed that argv runs, "" for none.
func preset(allowed [][]string, argv []arg) string {
	i := slices.IndexFunc(allowed, func(words []string) bool {
		return len(words) > 0 && len(argv) >= len(words) && slices.EqualFunc(words, argv[:len(words)], func(word string, a arg) bool {
			return a.value == word // a part nobody knows has a mark that no word has
		})
	})
	if i < 0 {
		return ""
	}
	return strings.Join(allowed[i], " ")
}
