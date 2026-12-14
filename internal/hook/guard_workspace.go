package hook

import (
	"os"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/workspace"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// GuardWorkspace blocks every prompt of a session whose directory belongs to another
// workspace than the session's (INV-10, ADR 0016). The launcher cannot refuse such a session:
// Claude Code starts background processes before it knows their directory.
const GuardWorkspace = "guard-workspace"

// checkWorkspace runs the check; tests replace it.
var checkWorkspace = guardWorkspace

// getwd is the hook's own folder, which Claude Code starts in the session's folder; tests
// replace it.
var getwd = os.Getwd

func guardWorkspace(in Input, getenv func(string) string) Result {
	if in.Cwd == "" {
		// An event without cwd still has a session to check: fall back to the folder the
		// hook runs in, and block when even that is unknown (ADR 0036).
		dir, err := getwd()
		if err != nil || dir == "" {
			return block(msg.New("internal.unexpected", map[string]string{"summary": msg.Text("hook.no_cwd", map[string]string{"name": GuardWorkspace})}))
		}
		in.Cwd = dir
	}
	home, dirs, err := xdg.Session(getenv)
	if err != nil {
		return block(msg.New("state.no_home", nil))
	}
	// A profile that cannot be read stops the session, as it stops the shim (ADR 0015):
	// without it no one can tell which workspace the directory belongs to. It is found
	// through the session's account, whatever $HOME the session has (ADR 0043).
	m, err := workspace.Load(dirs, home, getenv, "")
	if err != nil {
		return block(err)
	}
	if err := m.CheckSession(in.Cwd, getenv); err != nil {
		return block(err)
	}
	return Result{Exit: ExitAllow}
}
