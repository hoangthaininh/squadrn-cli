package hook

import (
	"context"

	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/workspace"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// guardBashAt is guardBash at the safety level of the session's workspace: at "off" only the
// rule for squadrn's own secrets is left, and what cannot be checked for it (ADR 0080). The profile is read only for a command
// about to be blocked, which few are.
func guardBashAt(ctx context.Context, in Input, getenv func(string) string) Result {
	r := guardBash(ctx, in)
	if r.Exit != ExitBlock || sessionSafety(in, getenv) != profile.SafetyOff {
		return r
	}
	return checkBashCommand(ctx, in, &checker{secretsOnly: true})
}

// sessionSafety is the safety level of the session's workspace in the approved profile, and full
// in any doubt. A repository can set variables in its own .claude/settings.json, SQUADRN_WORKSPACE
// among them, and must not lower the rules that way. So the workspace must also be the one of the
// folder the session started in, CLAUDE_PROJECT_DIR, and the profile is found through the
// account's folder alone: a repository can set neither (tried on 2.1.352). Codex gives its hooks
// no project folder, only the cwd.
func sessionSafety(in Input, getenv func(string) string) profile.Safety {
	dir, account := getenv("CLAUDE_PROJECT_DIR"), getenv("CLAUDE_CONFIG_DIR")
	if dir == "" {
		dir, account = in.Cwd, getenv("CODEX_HOME")
	}
	home, dirs, ok := xdg.AccountSession(account)
	if !ok || dir == "" {
		return profile.SafetyFull
	}
	m, err := workspace.Load(dirs, home, getenv, "")
	if err != nil {
		return profile.SafetyFull
	}
	ws, ok := m.Resolve(dir)
	if !ok || ws.Name != getenv("SQUADRN_WORKSPACE") {
		return profile.SafetyFull
	}
	return ws.SafetyLevel()
}
