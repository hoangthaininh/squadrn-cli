package hook

import (
	"context"
	"slices"

	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/workspace"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// guardBashAt is guardBash at the safety level of the session's workspace: at "off" only the
// rule for squadrn's own secrets is left, and what cannot be checked for it (ADR 0080). The profile
// is read only for a command about to be blocked, or one that asks to leave the sandbox.
func guardBashAt(ctx context.Context, in Input, getenv func(string) string) Result {
	r := guardBash(ctx, in)
	if r.Exit != ExitBlock {
		for _, left := range []func(context.Context, Input, func(string) string) Result{askApproval, askOutside} {
			if a := left(ctx, in, getenv); a.Stdout != "" || a.Exit == ExitBlock {
				return a
			}
		}
		return r
	}
	if sessionSafety(in, getenv) != profile.SafetyOff {
		return r
	}
	return checkBashCommand(ctx, in, &checker{secretsOnly: true})
}

// sessionSafety is the safety level of the session's workspace, and full in any doubt.
func sessionSafety(in Input, getenv func(string) string) profile.Safety {
	ws, ok := approvedWorkspace(in, getenv)
	if !ok {
		return profile.SafetyFull
	}
	return ws.SafetyLevel()
}

// approvedWorkspace is the session's workspace in the approved profile, false in any doubt. A
// repository can set variables in its own .claude/settings.json, SQUADRN_WORKSPACE
// among them, and must not lower the rules that way. So the workspace must also be the one of the
// folder the session started in, CLAUDE_PROJECT_DIR, and the profile is found through the
// account's folder alone: a repository can set neither (tried on 2.1.352). Codex gives its hooks
// no project folder, only the cwd.
func approvedWorkspace(in Input, getenv func(string) string) (profile.Workspace, bool) {
	dir, account := getenv("CLAUDE_PROJECT_DIR"), getenv("CLAUDE_CONFIG_DIR")
	own := dir != "" && account == "" // the user's own ~/.claude (ADR 0079)
	if dir == "" {
		dir, account = in.Cwd, getenv("CODEX_HOME")
	}
	home, dirs, ok := xdg.AccountSession(account)
	if own {
		home, dirs, ok = ownSession(getenv)
	}
	if !ok || dir == "" {
		return profile.Workspace{}, false
	}
	m, err := workspace.Load(dirs, home, getenv, "")
	if err != nil {
		return profile.Workspace{}, false
	}
	ws, ok := m.Resolve(dir)
	if !ok || ws.Name != getenv("SQUADRN_WORKSPACE") {
		return profile.Workspace{}, false
	}
	if own && !slices.Contains(ws.Pool(profile.AgentClaude), m.Adopted) { // no pool holds "", for none
		return profile.Workspace{}, false
	}
	return ws, true
}

// ownSession finds squadrn's folders for a session of the user's own ~/.claude, which no account
// folder leads to: through HOME and the XDG variables, which a repository cannot set either
// (tried on 2.1.352). It can set SQUADRN_HOME, so with that there is no telling.
func ownSession(getenv func(string) string) (string, xdg.Dirs, bool) {
	home, err := xdg.Home(getenv)
	if err != nil || getenv("SQUADRN_HOME") != "" {
		return "", xdg.Dirs{}, false
	}
	return home, xdg.DirsFor(home, getenv), true
}
