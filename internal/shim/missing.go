package shim

import (
	"os"
	"path/filepath"
	"slices"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/workspace"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// The shims are there whether or not their agent is, so that one installed later starts through
// squadrn at once. These two say so when nobody else would (ADR 0081).

// notInstalled is what the shim stops with when there is no real agent: err, dependency.missing,
// for one the profile needs or when that cannot be told, else agent.not_installed, which exits as
// a shell does for a command it does not find.
func (r Request) notInstalled(err error, dirs xdg.Dirs, home string) error {
	if r.Explicit || r.Editor {
		return err
	}
	reason := msg.Text("shim.reason.disabled", nil) // the question is what happens without squadrn
	if r.Getenv("SQUADRN_DISABLE") != "1" {
		reason = msg.Text("shim.reason.unused", nil)
		m, loadErr := workspace.Load(dirs, home, r.Getenv, r.Version)
		if loadErr != nil || m.Uses(profile.Agent(r.Agent)) {
			return err
		}
	}
	return msg.New("agent.not_installed", map[string]string{"name": r.Agent, "reason": reason, "install_url": installURL(r.Agent)})
}

// unmanaged is the command that brings the agent under squadrn, for a session that starts without
// it because the profile has no account for the agent; "" for any other start.
func (r Request) unmanaged(m workspace.Machine, dirs xdg.Dirs) string {
	switch a := profile.Agent(r.Agent); {
	case r.Editor || m.Uses(a) || !opensSession(r.Agent, r.Args, dirs.State):
		return ""
	case slices.ContainsFunc(profile.Agents(), m.Uses): // init has nothing more to set up
		return "sqd account add " + r.Agent + " <name>"
	}
	return "sqd init"
}

// firstTime reports whether the shim says for the first time on this machine that agent runs
// without squadrn, and notes it. When it cannot note it, it is not: better never than every time.
func firstTime(dirs xdg.Dirs, agent string) bool {
	dir := filepath.Join(dirs.State, "hinted")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return false
	}
	f, err := os.OpenFile(filepath.Join(dir, agent), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) //nolint:gosec // squadrn's own state
	if err != nil {
		return false
	}
	return f.Close() == nil
}
