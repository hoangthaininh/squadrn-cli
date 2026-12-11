package usage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// docsSample is the full status line input of Customize your status line, "Available data".
const docsSample = `{
  "cwd": "/current/working/directory",
  "session_id": "abc123...",
  "session_name": "my-session",
  "transcript_path": "/path/to/transcript.jsonl",
  "model": {"id": "claude-opus-5-5", "display_name": "Opus"},
  "workspace": {"current_dir": "/current/working/directory", "project_dir": "/original/project/directory", "added_dirs": []},
  "version": "2.1.90",
  "cost": {"total_cost_usd": 0.01234, "total_duration_ms": 45000},
  "context_window": {"total_input_tokens": 15500, "used_percentage": 8, "current_usage": null},
  "rate_limits": {
    "five_hour": {"used_percentage": 23.5, "resets_at": 1738425600},
    "seven_day": {"used_percentage": 41.2, "resets_at": 1738857600},
    "spend_limit": {"used_percentage": 62.8, "resets_at": 1740787200, "used_usd": 314.12, "limit_usd": 500, "period": "monthly"}
  },
  "vim": {"mode": "NORMAL"}
}`

var now = time.Date(2025, 2, 1, 14, 0, 0, 0, time.UTC)

func TestFromStatusLine_ReadsBothWindowsOfTheDocsSample(t *testing.T) {
	r, ok := FromStatusLine([]byte(docsSample), "acme-claude", now)
	if !ok {
		t.Fatal("FromStatusLine = not ok")
	}
	if r.Account != "acme-claude" || r.Agent != "claude" || !r.ObservedAt.Equal(now) {
		t.Errorf("reading = %+v", r)
	}
	if r.FiveHour == nil || r.FiveHour.UsedPercent != 23.5 || !r.FiveHour.ResetsAt.Equal(time.Unix(1738425600, 0)) {
		t.Errorf("five_hour = %+v", r.FiveHour)
	}
	if r.SevenDay == nil || r.SevenDay.UsedPercent != 41.2 || !r.SevenDay.ResetsAt.Equal(time.Unix(1738857600, 0)) {
		t.Errorf("seven_day = %+v", r.SevenDay)
	}
}

func TestFromStatusLine_ToleratesWhatIsMissingOrOdd(t *testing.T) {
	tests := []struct {
		name, input string
		ok          bool
		five, seven bool
	}{
		{"no rate_limits, as on older Claude Code or other plans", `{"model":{"display_name":"Opus"}}`, false, false, false},
		{"rate_limits null", `{"rate_limits":null}`, false, false, false},
		{"rate_limits empty", `{"rate_limits":{}}`, false, false, false},
		{"only five_hour", `{"rate_limits":{"five_hour":{"used_percentage":5,"resets_at":1738425600}}}`, true, true, false},
		{"only seven_day", `{"rate_limits":{"seven_day":{"used_percentage":5}}}`, true, false, true},
		{"percentage as a string", `{"rate_limits":{"five_hour":{"used_percentage":"5"},"seven_day":{"used_percentage":1}}}`, true, false, true},
		{"percentage out of range", `{"rate_limits":{"five_hour":{"used_percentage":140}}}`, false, false, false},
		{"window of another shape", `{"rate_limits":{"five_hour":[1,2],"seven_day":{"used_percentage":1}}}`, true, false, true},
		{"rate_limits of another shape", `{"rate_limits":"soon"}`, false, false, false},
		{"garbage", `not json`, false, false, false},
		{"empty", ``, false, false, false},
		{"truncated", docsSample[:200], false, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, ok := FromStatusLine([]byte(tt.input), "acme-claude", now)
			if ok != tt.ok || (r.FiveHour != nil) != tt.five || (r.SevenDay != nil) != tt.seven {
				t.Errorf("FromStatusLine = %+v, %v", r, ok)
			}
		})
	}
}

func TestFromStatusLine_BadResetLeavesItUnknown(t *testing.T) {
	r, ok := FromStatusLine([]byte(`{"rate_limits":{"five_hour":{"used_percentage":5,"resets_at":"later"}}}`), "a-claude", now)
	if !ok || !r.FiveHour.ResetsAt.IsZero() || r.FiveHour.Reset(now) {
		t.Errorf("reading = %+v, %v", r.FiveHour, ok)
	}
}

func TestWindow_CountsAsZeroOnceReset(t *testing.T) {
	w := Window{UsedPercent: 90, ResetsAt: now.Add(time.Minute)}
	if w.Reset(now) || w.UsedAt(now) != 90 {
		t.Errorf("before the reset: Reset = %v, UsedAt = %v", w.Reset(now), w.UsedAt(now))
	}
	later := now.Add(time.Minute)
	if !w.Reset(later) || w.UsedAt(later) != 0 {
		t.Errorf("at the reset: Reset = %v, UsedAt = %v", w.Reset(later), w.UsedAt(later))
	}
}

func TestReading_StaleAfterFiveHours(t *testing.T) {
	r := Reading{ObservedAt: now}
	if !r.Fresh(now.Add(StaleAfter)) || r.Fresh(now.Add(StaleAfter+time.Second)) {
		t.Error("a reading is fresh for exactly StaleAfter")
	}
}

func reading(account string, pct float64, at time.Time) Reading {
	return Reading{Account: account, Agent: "claude", FiveHour: &Window{UsedPercent: pct, ResetsAt: now.Add(time.Hour)}, ObservedAt: at}
}

func TestStore_RecordsPrivatelyAndLoadsBack(t *testing.T) {
	s := NewStore(filepath.Join(t.TempDir(), "state"))
	wrote, err := s.Record(reading("acme-claude", 40, now))
	if err != nil || !wrote {
		t.Fatalf("Record = %v, %v", wrote, err)
	}
	fi, err := os.Stat(filepath.Join(s.Dir(), "acme-claude.json"))
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("file: %v, %v; want mode 0600", fi, err)
	}
	if di, err := os.Stat(s.Dir()); err != nil || di.Mode().Perm() != 0o700 {
		t.Fatalf("dir: %v, %v; want mode 0700", di, err)
	}
	got, ok, err := s.Load("acme-claude")
	if err != nil || !ok || got.FiveHour.UsedPercent != 40 || !got.ObservedAt.Equal(now) {
		t.Fatalf("Load = %+v, %v, %v", got, ok, err)
	}
	entries, _ := os.ReadDir(s.Dir())
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".sqd-tmp-") {
			t.Errorf("temporary file left: %s", e.Name())
		}
	}
}

func TestStore_ThrottlesUnchangedReadings(t *testing.T) {
	s := NewStore(t.TempDir())
	mustRecord := func(r Reading, want bool) {
		t.Helper()
		if wrote, err := s.Record(r); err != nil || wrote != want {
			t.Fatalf("Record(%v at %v) = %v, %v; want %v", r.FiveHour.UsedPercent, r.ObservedAt, wrote, err, want)
		}
	}
	mustRecord(reading("acme-claude", 40, now), true)
	mustRecord(reading("acme-claude", 40, now.Add(30*time.Second)), false)
	mustRecord(reading("acme-claude", 41, now.Add(31*time.Second)), true)
	mustRecord(reading("acme-claude", 41, now.Add(91*time.Second)), true)
	got, _, _ := s.Load("acme-claude")
	if !got.ObservedAt.Equal(now.Add(91 * time.Second)) {
		t.Errorf("ObservedAt = %v", got.ObservedAt)
	}
}

func TestStore_RefusesNamesThatAreNotAccounts(t *testing.T) {
	s := NewStore(t.TempDir())
	for _, name := range []string{"", "..", "../x", "A", "a/b"} {
		if wrote, err := s.Record(reading(name, 1, now)); wrote || err != nil {
			t.Errorf("Record(%q) = %v, %v; want refused", name, wrote, err)
		}
	}
	if wrote, _ := s.Record(Reading{Account: "acme-claude", ObservedAt: now}); wrote {
		t.Error("an empty reading was recorded")
	}
}

func TestStore_AllSkipsWhatIsNotAReading(t *testing.T) {
	s := NewStore(t.TempDir())
	if all, err := s.All(); err != nil || len(all) != 0 {
		t.Fatalf("All on a missing folder = %v, %v", all, err)
	}
	if _, err := s.Record(reading("acme-claude", 10, now)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Record(reading("home-claude", 20, now)); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{"broken-claude.json": "{", "notes.txt": "x", "other-claude.json": `{"account":"someone-else"}`} {
		if err := os.WriteFile(filepath.Join(s.Dir(), name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	all, err := s.All()
	if err != nil || len(all) != 2 || all["acme-claude"].FiveHour.UsedPercent != 10 || all["home-claude"].FiveHour.UsedPercent != 20 {
		t.Fatalf("All = %+v, %v", all, err)
	}
}
