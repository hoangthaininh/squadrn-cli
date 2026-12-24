package hook

import (
	"testing"
	"time"

	"github.com/hoangthaininh/squadrn-cli/internal/session"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

const sessionID = "0a1b2c3d-4e5f-4061-8293-a4b5c6d7e8f9"

func event(name string, extra map[string]any) map[string]any {
	in := map[string]any{"hook_event_name": name, "session_id": sessionID, "cwd": "/w/acme/api",
		"transcript_path": "/p/" + sessionID + ".jsonl", "prompt": "secret plans"}
	for k, v := range extra {
		in[k] = v
	}
	return in
}

func TestTrackSession_RecordsTheStateAndNoPrompt(t *testing.T) {
	m, _ := limitMachine(t)
	store := session.NewStore(xdg.DirsFor(m.home, m.getenv).State)
	for _, step := range []struct {
		in   map[string]any
		want session.State
	}{
		{event("SessionStart", map[string]any{"source": "startup"}), session.Idle},
		{event("UserPromptSubmit", nil), session.Working},
		{event("Notification", map[string]any{"notification_type": "permission_prompt", "message": "Claude needs your permission"}), session.Waiting},
		{event("PostToolUse", nil), session.Working},
		{event("SessionStart", map[string]any{"source": "compact"}), session.Working},
		{event("Stop", nil), session.Idle},
		{event("PostToolUse", map[string]any{"agent_id": "agent-abc123"}), session.Idle},
		{event("PostToolUse", nil), session.Working},
		{event("StopFailure", map[string]any{"error": "rate_limit"}), session.Limited},
		{event("SessionEnd", map[string]any{"reason": "prompt_input_exit"}), session.Ended},
	} {
		code, stdout, stderr := m.main(t, TrackSession, step.in)
		if code != ExitAllow || stdout != "" || stderr != "" {
			t.Fatalf("%v: exit %d, stdout %q, stderr %q", step.in["hook_event_name"], code, stdout, stderr)
		}
		s, ok, err := store.Load(sessionID)
		if err != nil || !ok || s.State != step.want {
			t.Fatalf("%v: %+v, %v, %v; want %s", step.in["hook_event_name"], s, ok, err, step.want)
		}
		if s.Workspace != "acme" || s.Account != "acme-a" || s.Cwd != "/w/acme/api" || s.Agent != "claude" {
			t.Fatalf("stored %+v", s)
		}
	}
}

func TestTrackSession_IgnoresWhatItCannotName(t *testing.T) {
	for name, tweak := range map[string]func(machine, map[string]any){
		"id not a UUID":   func(_ machine, in map[string]any) { in["session_id"] = "../../x" },
		"no id":           func(_ machine, in map[string]any) { delete(in, "session_id") },
		"default account": func(m machine, _ map[string]any) { delete(m.env, "CLAUDE_CONFIG_DIR") },
	} {
		t.Run(name, func(t *testing.T) {
			m, _ := limitMachine(t)
			in := event("UserPromptSubmit", nil)
			tweak(m, in)
			if code, stdout, stderr := m.main(t, TrackSession, in); code != ExitAllow || stdout != "" || stderr != "" {
				t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
			}
			if list, _ := session.NewStore(xdg.DirsFor(m.home, m.getenv).State).List(); len(list) != 0 {
				t.Errorf("stored %+v", list)
			}
		})
	}
}

func TestTrackSession_BadInputPassesSilently(t *testing.T) {
	m, _ := limitMachine(t)
	now = func() time.Time { return limitNow }
	for _, in := range []string{"", "[]", "not json"} {
		if code, stdout, stderr := m.main(t, TrackSession, in); code != ExitAllow || stdout != "" || stderr != "" {
			t.Errorf("%q: exit %d, stdout %q, stderr %q", in, code, stdout, stderr)
		}
	}
}
