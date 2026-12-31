package hook

import (
	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/session"
	"github.com/hoangthaininh/squadrn-cli/internal/workspace"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// TrackSession records what a session of a squadrn account is doing, from the events of
// its turn, so sqd ps can list it (ADR 0047). It runs in the background ("async"), writes
// nothing to stdout, and always exits 0, so it can never change a session. It stores no
// prompt, message or tool input.
const TrackSession = "track-session"

// TrackCodex is TrackSession for Codex, whose events have the same fields (ADR 0073). It has
// a name of its own because Codex started inside a Claude Code session inherits
// CLAUDE_CONFIG_DIR too, so the environment does not tell which agent asks.
const TrackCodex = "track-codex-session"

func trackSession(in Input, ag profile.Agent, getenv func(string) string) Result {
	if !session.ValidID(in.SessionID) {
		return Result{Exit: ExitAllow}
	}
	home, dirs, err := xdg.Session(getenv)
	if err != nil {
		return Result{Exit: ExitAllow}
	}
	account, ok := workspace.SessionHomes(dirs, home).Named(ag, getenv(agent.AccountVar(ag)))
	if !ok {
		return Result{Exit: ExitAllow} // a session squadrn did not start
	}
	store := session.NewStore(dirs.State)
	base := session.Session{
		ID: in.SessionID, Agent: string(ag), Workspace: getenv("SQUADRN_WORKSPACE"),
		Account: account, Cwd: in.Cwd, Transcript: in.TranscriptPath,
	}
	ev := session.Event{
		Name: in.HookEventName, NotificationType: in.NotificationType, Error: in.Error,
		Source: in.Source,
		// Codex does not say when a tool ran in a subagent, so there it may always have.
		Subagent: in.AgentID != "" || ag == profile.AgentCodex,
	}
	// A record for sqd ps; never worth failing a session over.
	_ = store.Update(in.SessionID, func(old session.Session, stored bool) (session.Session, bool) {
		return session.Apply(old, stored, base, ev, now())
	})
	return Result{Exit: ExitAllow}
}
