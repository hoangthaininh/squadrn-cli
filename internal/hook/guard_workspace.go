package hook

import (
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

func guardWorkspace(in Input, getenv func(string) string) Result {
	if in.Cwd == "" {
		return Result{Exit: ExitAllow}
	}
	home, err := xdg.Home(getenv)
	if err != nil {
		return block(msg.New("state.no_home", nil))
	}
	// A profile that cannot be read stops the session, as it stops the shim (ADR 0015):
	// without it no one can tell which workspace the directory belongs to.
	m, err := workspace.Load(xdg.DirsFor(home, getenv), home, getenv, "")
	if err != nil {
		return block(err)
	}
	if err := m.CheckSession(in.Cwd, getenv); err != nil {
		return block(err)
	}
	return Result{Exit: ExitAllow}
}
