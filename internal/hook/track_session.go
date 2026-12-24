package hook

import (
	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/session"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// TrackSession records what a session of a squadrn account is doing, from the events of
// its turn, so sqd ps can list it (ADR 0047). It runs in the background ("async"), writes
// nothing to stdout, and always exits 0, so it can never change a session. It stores no
// prompt, message or tool input.
const TrackSession = "track-session"

func trackSession(in Input, getenv func(string) string) Result {
	if !session.ValidID(in.SessionID) {
		return Result{Exit: ExitAllow}
	}
	_, dirs, err := xdg.Session(getenv)
	if err != nil {
		return Result{Exit: ExitAllow}
	}
	account, ok := agent.AccountNamed(dirs, getenv("CLAUDE_CONFIG_DIR"))
	if !ok {
		return Result{Exit: ExitAllow} // a session squadrn did not start
	}
	store := session.NewStore(dirs.State)
	old, stored, err := store.Load(in.SessionID)
	if err != nil {
		return Result{Exit: ExitAllow}
	}
	base := session.Session{
		ID: in.SessionID, Agent: string(profile.AgentClaude), Workspace: getenv("SQUADRN_WORKSPACE"),
		Account: account, Cwd: in.Cwd, Transcript: in.TranscriptPath,
	}
	ev := session.Event{
		Name: in.HookEventName, NotificationType: in.NotificationType, Error: in.Error,
		Source: in.Source, Subagent: in.AgentID != "",
	}
	if sess, write := session.Apply(old, stored, base, ev, now()); write {
		_ = store.Save(sess) // a record for sqd ps; never worth failing a session over
	}
	return Result{Exit: ExitAllow}
}
