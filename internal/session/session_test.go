package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const id = "0a1b2c3d-4e5f-4061-8293-a4b5c6d7e8f9"

var t0 = time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)

func noFile(string) (time.Time, bool) { return time.Time{}, false }

func TestApply_FollowsTheTurn(t *testing.T) {
	base := Session{ID: id, Agent: "claude", Workspace: "acme", Account: "acme-claude", Cwd: "/w/acme", Transcript: "/t.jsonl"}
	steps := []struct {
		ev   Event
		want State
	}{
		{Event{Name: "SessionStart"}, Idle},
		{Event{Name: "UserPromptSubmit"}, Working},
		{Event{Name: "PostToolUse"}, Working},
		{Event{Name: "Notification", NotificationType: "permission_prompt"}, Waiting},
		{Event{Name: "Notification", NotificationType: "auth_success"}, Waiting},
		{Event{Name: "PostToolUse"}, Working},
		{Event{Name: "Notification", NotificationType: "elicitation_dialog"}, Waiting},
		{Event{Name: "Stop"}, Idle},
		{Event{Name: "Notification", NotificationType: "idle_prompt"}, Idle},
		{Event{Name: "UserPromptSubmit"}, Working},
		// Compaction starts the session again in the middle of a turn, or between turns.
		{Event{Name: "SessionStart", Source: "compact"}, Working},
		{Event{Name: "PostToolUse"}, Working},
		{Event{Name: "Stop"}, Idle},
		{Event{Name: "SessionStart", Source: "compact"}, Idle},
		// A Stop hook may block, and Claude goes on; a background subagent's tool is no sign of it.
		{Event{Name: "PostToolUse", Subagent: true}, Idle},
		{Event{Name: "PostToolUse"}, Working},
		{Event{Name: "StopFailure", Error: "rate_limit"}, Limited},
		{Event{Name: "PostToolUse"}, Limited},
		{Event{Name: "UserPromptSubmit"}, Working},
		{Event{Name: "StopFailure", Error: "server_error"}, Failed},
		{Event{Name: "SessionEnd"}, Ended},
		{Event{Name: "Stop"}, Ended}, // a late background event does not reopen it
		{Event{Name: "SessionStart", Source: "resume"}, Idle},
	}
	var s Session
	stored := false
	at := t0
	for i, step := range steps {
		at = at.Add(10 * time.Second)
		var write bool
		s, write = Apply(s, stored, base, step.ev, at)
		stored = true
		if s.State != step.want {
			t.Fatalf("step %d %+v: state %s, want %s", i, step.ev, s.State, step.want)
		}
		if i == 0 && (!write || !s.Started.Equal(at) || s.Account != "acme-claude" || s.Workspace != "acme") {
			t.Fatalf("first event: %+v, write %v", s, write)
		}
	}
	if !s.Started.Equal(at) {
		t.Errorf("a session started again keeps its old start: %v", s.Started)
	}
}

func TestApply_WritesOnChangeOrAfterAMinute(t *testing.T) {
	base := Session{ID: id, Account: "a"}
	s, _ := Apply(Session{}, false, base, Event{Name: "UserPromptSubmit"}, t0)
	if _, write := Apply(s, true, base, Event{Name: "PostToolUse"}, t0.Add(30*time.Second)); write {
		t.Error("an event that changes nothing wrote within a minute")
	}
	s2, write := Apply(s, true, base, Event{Name: "PostToolUse"}, t0.Add(2*time.Minute))
	if !write || !s2.Updated.Equal(t0.Add(2*time.Minute)) || !s2.Since.Equal(t0) {
		t.Errorf("after a minute: write %v, %+v; want updated moved and since kept", write, s2)
	}
}

// A session whose record is a day old and whose name is set now is found at once.
func TestApply_WritesANewNameOrAddressAtOnce(t *testing.T) {
	base := Session{ID: id, Account: "a", Address: "uds:/run/1"}
	s, _ := Apply(Session{}, false, base, Event{Name: "UserPromptSubmit"}, t0)
	base.Name = strings.Repeat("é", maxName+5)
	s, write := Apply(s, true, base, Event{Name: "UserPromptSubmit"}, t0.Add(time.Second))
	if !write || s.Name != strings.Repeat("é", maxName) {
		t.Errorf("name: write %v, %+v", write, s)
	}
	if _, write := Apply(s, true, base, Event{Name: "UserPromptSubmit"}, t0.Add(2*time.Second)); write {
		t.Error("the same long name wrote again")
	}
	base.Address = "uds:/run/2"
	if s, write := Apply(s, true, base, Event{Name: "SessionStart", Source: "compact"}, t0.Add(2*time.Second)); !write || s.Address != "uds:/run/2" {
		t.Errorf("address: write %v, %+v", write, s)
	}
}

// The gate speaks for the work Claude stopped with: not for a turn that runs, also one that a background
// task started without a prompt, and not for the next prompt, also one that is interrupted.
func TestGateResult_IsForTheWorkAsItIs(t *testing.T) {
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	s := Session{State: Idle, Gate: Gate{Result: GatePassed}, Updated: now}
	if s.GateResult() != GatePassed {
		t.Error("idle: no result")
	}
	for _, state := range []State{Working, Waiting} {
		if r := (Session{State: state, Gate: s.Gate}).GateResult(); r != "" {
			t.Errorf("%s: %q", state, r)
		}
	}
	s, _ = Apply(s, true, Session{}, Event{Name: "UserPromptSubmit"}, now)
	s, _ = Apply(s, true, Session{}, Event{Name: "Interrupt"}, now)
	if s.State != Idle || s.GateResult() != "" {
		t.Errorf("interrupted: %s %q", s.State, s.GateResult())
	}
	busy := Session{State: Working, Gate: Gate{Tries: 2}, Updated: now}
	if got, write := Apply(busy, true, Session{}, Event{Name: "UserPromptSubmit"}, now); !write || got.Gate != (Gate{}) {
		t.Errorf("a prompt while Claude works: write %v, %+v", write, got.Gate)
	}
}

func TestReachable_OnlyASocket(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, address := range []string{"", "uds:", "uds:" + file, "uds:" + file + "-gone", file} {
		if (Session{Address: address}).Reachable() {
			t.Errorf("%q is reachable", address)
		}
	}
}

func TestApply_FirstSeenMidTurnIsWorking(t *testing.T) {
	s, write := Apply(Session{}, false, Session{ID: id}, Event{Name: "PostToolUse"}, t0)
	if !write || s.State != Working {
		t.Errorf("Apply = %+v, %v", s, write)
	}
}

func TestStale_LooksAtTheTranscriptToo(t *testing.T) {
	s := Session{ID: id, State: Working, Updated: t0, Transcript: "/t.jsonl"}
	if !s.Stale(t0.Add(StaleAfter), noFile) {
		t.Error("not stale after six hours without a sign")
	}
	recent := func(string) (time.Time, bool) { return t0.Add(5 * time.Hour), true }
	if s.Stale(t0.Add(StaleAfter), recent) {
		t.Error("stale although the transcript changed an hour ago")
	}
	s.State = Ended
	if s.Stale(t0.Add(48*time.Hour), noFile) {
		t.Error("an ended session is stale")
	}
}

func TestStore_RefusesIDsThatAreNotUUIDs(t *testing.T) {
	s := NewStore(t.TempDir())
	for _, bad := range []string{"", "abc123", "../x", id + "/..", "0A1B2C3D-4E5F-4061-8293-A4B5C6D7E8F9"} {
		if err := s.Save(Session{ID: bad}); err != nil {
			t.Fatal(err)
		}
		if _, ok, _ := s.Load(bad); ok {
			t.Errorf("%q was stored", bad)
		}
	}
	if entries, _ := os.ReadDir(s.Dir()); len(entries) != 0 {
		t.Errorf("files written: %v", entries)
	}
}

func TestStore_SavesPrivatelyAndLists(t *testing.T) {
	s := NewStore(t.TempDir())
	sess := Session{ID: id, Agent: "claude", Account: "a", State: Idle, Started: t0, Since: t0, Updated: t0}
	if err := s.Save(sess); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(filepath.Join(s.Dir(), id+".json"))
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("file: %v, %v", fi, err)
	}
	if err := os.WriteFile(filepath.Join(s.Dir(), "junk.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	list, err := s.List()
	if err != nil || len(list) != 1 || list[0].ID != id {
		t.Errorf("List = %+v, %v", list, err)
	}
}

func TestStore_PrunesOnlyOldEndedOrStale(t *testing.T) {
	s := NewStore(t.TempDir())
	now := t0.Add(30 * 24 * time.Hour)
	ids := map[string]Session{
		"00000000-0000-4000-8000-000000000001": {State: Ended, Updated: now.Add(-8 * 24 * time.Hour)},   // old, ended: goes
		"00000000-0000-4000-8000-000000000002": {State: Working, Updated: now.Add(-8 * 24 * time.Hour)}, // old, stale: goes
		"00000000-0000-4000-8000-000000000003": {State: Ended, Updated: now.Add(-2 * 24 * time.Hour)},   // recent: stays
		"00000000-0000-4000-8000-000000000004": {State: Idle, Updated: now.Add(-time.Hour)},             // open: stays
	}
	for sid, sess := range ids {
		sess.ID = sid
		if err := s.Save(sess); err != nil {
			t.Fatal(err)
		}
	}
	n, err := s.Prune(now, noFile)
	if err != nil || n != 2 {
		t.Fatalf("Prune = %d, %v", n, err)
	}
	list, _ := s.List()
	if len(list) != 2 {
		t.Errorf("left %+v", list)
	}
	for _, sess := range list {
		if sess.ID[len(sess.ID)-1] != '3' && sess.ID[len(sess.ID)-1] != '4' {
			t.Errorf("kept %s", sess.ID)
		}
	}
}
