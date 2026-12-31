package hook

import (
	"os"
	"path/filepath"
	"strings"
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

// Where to message a session and its name go with it, and the token of its inbox never does
// (INV-6, ADR 0082).
func TestTrackSession_RecordsNameAndAddress(t *testing.T) {
	m, _ := limitMachine(t)
	dirs := xdg.DirsFor(m.home, m.getenv)
	store := session.NewStore(dirs.State)
	m.env["CLAUDE_CODE_MESSAGING_TOKEN"] = "tok-must-not-be-stored"
	for _, step := range []struct {
		in                  map[string]any
		socket, name, addrs string
	}{
		{event("SessionStart", map[string]any{"session_title": "backend"}), "/run/1.sock", "backend", "uds:/run/1.sock"},
		{event("Stop", nil), "/run/1.sock", "backend", "uds:/run/1.sock"}, // an event without the name keeps it
		{event("UserPromptSubmit", map[string]any{"session_title": "api"}), "/run/1.sock", "api", "uds:/run/1.sock"},
		{event("SessionStart", map[string]any{"source": "resume", "session_title": "api"}), "/run/2.sock", "api", "uds:/run/2.sock"},
		{event("UserPromptSubmit", nil), "relative.sock", "", ""},
		{event("UserPromptSubmit", nil), "/run/a\nb.sock", "", ""},
	} {
		m.env["CLAUDE_CODE_MESSAGING_SOCKET"] = step.socket
		if code, stdout, stderr := m.main(t, TrackSession, step.in); code != ExitAllow || stdout != "" || stderr != "" {
			t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
		}
		s, _, err := store.Load(sessionID)
		if err != nil || s.Name != step.name || s.Address != step.addrs {
			t.Errorf("%v with %q: name %q, address %q, %v; want %q, %q", step.in["hook_event_name"], step.socket, s.Name, s.Address, err, step.name, step.addrs)
		}
		data, err := os.ReadFile(filepath.Join(store.Dir(), sessionID+".json"))
		if err != nil || strings.Contains(string(data), "tok-must-not") {
			t.Errorf("the record holds the token, or cannot be read: %v", err)
		}
	}
}

// Codex inside a Claude Code session inherits its variables, and takes no messages itself.
func TestTrackCodex_HasNoAddress(t *testing.T) {
	m, _ := limitMachine(t)
	dirs := xdg.DirsFor(m.home, m.getenv)
	m.env["CODEX_HOME"] = filepath.Join(dirs.Data, "accounts", "codex", "acme-codex")
	m.env["CLAUDE_CODE_MESSAGING_SOCKET"] = "/run/1.sock"
	m.main(t, TrackCodex, event("SessionStart", map[string]any{"source": "startup"}))
	if s, ok, err := session.NewStore(dirs.State).Load(sessionID); !ok || err != nil || s.Address != "" {
		t.Errorf("stored %+v, %v, %v", s, ok, err)
	}
}

func TestNotePeers_TellsClaudeHowToFindOtherAccounts(t *testing.T) {
	m, _ := limitMachine(t)
	code, stdout, stderr := m.main(t, NotePeers, event("SessionStart", nil))
	if code != ExitAllow || stderr != "" || !strings.Contains(stdout, "sqd ps --peers") || !strings.Contains(stdout, "SendMessage") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if code, stdout, stderr := m.main(t, NotePeers, "not json"); code != ExitAllow || stdout != "" || stderr != "" {
		t.Errorf("bad input: exit %d, stdout %q, stderr %q", code, stdout, stderr)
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

// Codex names its own events and gets a hook of its own, since it may run inside a Claude Code
// session and inherit that one's account folder.
func TestTrackCodex_RecordsTheCodexAccount(t *testing.T) {
	m, _ := limitMachine(t)
	dirs := xdg.DirsFor(m.home, m.getenv)
	m.env["CODEX_HOME"] = filepath.Join(dirs.Data, "accounts", "codex", "acme-codex")
	store := session.NewStore(dirs.State)
	for _, step := range []struct {
		in   map[string]any
		want session.State
	}{
		{event("SessionStart", map[string]any{"source": "startup", "model": "m"}), session.Idle},
		{event("UserPromptSubmit", map[string]any{"turn_id": "t"}), session.Working},
		{event("PermissionRequest", map[string]any{"tool_name": "Bash"}), session.Waiting},
		{event("PostToolUse", map[string]any{"tool_name": "Bash"}), session.Working},
		{event("Interrupt", nil), session.Idle},
		{event("PostToolUse", map[string]any{"tool_name": "Bash"}), session.Idle}, // late, or a subagent's
		{event("UserPromptSubmit", nil), session.Working},
		{event("Stop", nil), session.Idle},
		{event("SessionEnd", map[string]any{"reason": "other"}), session.Ended},
	} {
		if code, stdout, stderr := m.main(t, TrackCodex, step.in); code != ExitAllow || stdout != "" || stderr != "" {
			t.Fatalf("%v: exit %d, stdout %q, stderr %q", step.in["hook_event_name"], code, stdout, stderr)
		}
		s, ok, err := store.Load(sessionID)
		if err != nil || !ok || s.State != step.want || s.Agent != "codex" || s.Account != "acme-codex" || s.Workspace != "acme" {
			t.Fatalf("%v: %+v, %v, %v; want %s", step.in["hook_event_name"], s, ok, err, step.want)
		}
	}
}
