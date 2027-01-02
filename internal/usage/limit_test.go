package usage

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func twoWindows(account string, five, seven float64, observed time.Time) Reading {
	return Reading{
		Account: account, Agent: "claude", ObservedAt: observed,
		FiveHour: &Window{UsedPercent: five, ResetsAt: now.Add(2 * time.Hour)},
		SevenDay: &Window{UsedPercent: seven, ResetsAt: now.Add(72 * time.Hour)},
	}
}

func TestMarkLimited_EndsAtTheResetOfTheFullWindow(t *testing.T) {
	tests := []struct {
		name       string
		five, week float64
		wantUntil  time.Time
		wantWindow string
	}{
		{"five hours full", 100, 40, now.Add(2 * time.Hour), FiveHour},
		{"seven days full", 60, 100, now.Add(72 * time.Hour), SevenDay},
		{"both full: the later reset", 100, 100, now.Add(72 * time.Hour), SevenDay},
		{"none full yet: the fullest", 97, 40, now.Add(2 * time.Hour), FiveHour},
		{"none full, the week fuller", 30, 95, now.Add(72 * time.Hour), SevenDay},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := NewStore(t.TempDir())
			if _, err := s.Record(twoWindows("acct-a", tt.five, tt.week, now.Add(-time.Minute))); err != nil {
				t.Fatal(err)
			}
			r, window, err := s.MarkLimited("acct-a", now)
			if err != nil {
				t.Fatal(err)
			}
			until, limited := r.Limited(now)
			if !limited || !until.Equal(tt.wantUntil) || window != tt.wantWindow {
				t.Errorf("limited %v until %v, window %q; want until %v, window %q", limited, until, window, tt.wantUntil, tt.wantWindow)
			}
			if back, ok, _ := s.Load("acct-a"); !ok || !back.LimitedUntil.Equal(tt.wantUntil) {
				t.Errorf("stored = %+v", back)
			}
		})
	}
}

func TestMarkLimited_WithoutAReadingLastsAWindowAtMost(t *testing.T) {
	s := NewStore(t.TempDir())
	r, window, err := s.MarkLimited("acct-a", now)
	if err != nil || window != "" {
		t.Fatalf("MarkLimited = %q, %v", window, err)
	}
	if until, limited := r.Limited(now.Add(time.Hour)); !limited || !until.IsZero() {
		t.Errorf("an hour later: limited %v until %v; want limited with no known end", limited, until)
	}
	if _, limited := r.Limited(now.Add(StaleAfter)); limited {
		t.Error("still limited after a whole 5-hour window")
	}
	if back, ok, _ := s.Load("acct-a"); !ok || !back.Empty() || back.Fresh(now) {
		t.Errorf("stored = %+v, %v; want a reading with no window that is not fresh", back, ok)
	}
}

func TestMarkLimited_WindowThatResetDoesNotCount(t *testing.T) {
	s := NewStore(t.TempDir())
	old := twoWindows("acct-a", 100, 40, now.Add(-3*time.Hour))
	old.FiveHour.ResetsAt = now.Add(-time.Hour) // the full window started over since
	if _, err := s.Record(old); err != nil {
		t.Fatal(err)
	}
	r, window, err := s.MarkLimited("acct-a", now)
	if err != nil {
		t.Fatal(err)
	}
	if until, _ := r.Limited(now); window != SevenDay || !until.Equal(now.Add(72*time.Hour)) {
		t.Errorf("window %q until %v; want the 7-day window", window, until)
	}
}

func TestRecord_KeepsTheLimitUntilAReadingShowsRoom(t *testing.T) {
	s := NewStore(t.TempDir())
	if _, err := s.Record(twoWindows("acct-a", 100, 40, now.Add(-time.Minute))); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.MarkLimited("acct-a", now); err != nil {
		t.Fatal(err)
	}
	limited := func(at time.Time) bool {
		r, _, _ := s.Load("acct-a")
		_, l := r.Limited(at)
		return l
	}

	// The status line shows the last answer again after the failure: still limited.
	if _, err := s.Record(twoWindows("acct-a", 100, 40, now.Add(2*time.Minute))); err != nil {
		t.Fatal(err)
	}
	if !limited(now.Add(3 * time.Minute)) {
		t.Fatal("the same values again ended the limit")
	}
	// A full window with other values is still no room.
	if _, err := s.Record(twoWindows("acct-a", 100, 41, now.Add(4*time.Minute))); err != nil {
		t.Fatal(err)
	}
	if !limited(now.Add(5 * time.Minute)) {
		t.Fatal("a reading still at 100% ended the limit")
	}
	// New values with room mean the account answered again.
	if _, err := s.Record(twoWindows("acct-a", 3, 41, now.Add(6*time.Minute))); err != nil {
		t.Fatal(err)
	}
	if limited(now.Add(7 * time.Minute)) {
		t.Error("a reading with room kept the limit")
	}
}

func TestRecord_DropsALimitThatEnded(t *testing.T) {
	s := NewStore(t.TempDir())
	if _, err := s.Record(twoWindows("acct-a", 100, 40, now.Add(-time.Minute))); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.MarkLimited("acct-a", now); err != nil {
		t.Fatal(err)
	}
	later := twoWindows("acct-a", 100, 40, now.Add(3*time.Hour)) // past the reset at now+2h
	if _, err := s.Record(later); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(s.dir, "acct-a.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "limited") {
		t.Errorf("an ended limit is still stored:\n%s", data)
	}
}

func TestReading_OldFileIsNotLimited(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir)
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		t.Fatal(err)
	}
	old := `{"account":"acct-a","agent":"claude","five_hour":{"used_percent":100,"resets_at":"2025-02-01T16:00:00Z"},"observed_at":"2025-02-01T13:59:00Z"}`
	if err := os.WriteFile(filepath.Join(s.dir, "acct-a.json"), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	r, ok, err := s.Load("acct-a")
	if err != nil || !ok {
		t.Fatalf("Load = %v, %v", ok, err)
	}
	if _, limited := r.Limited(now); limited {
		t.Error("a file without the limit fields reads as limited")
	}
}

func TestRank_OrdersByRoomThenUnknownThenFull(t *testing.T) {
	readings := map[string]Reading{
		"full":    twoWindows("full", 95, 40, now.Add(-time.Minute)),
		"busy":    twoWindows("busy", 60, 20, now.Add(-time.Minute)),
		"quiet":   twoWindows("quiet", 10, 30, now.Add(-time.Minute)),
		"weekly":  twoWindows("weekly", 5, 92, now.Add(-time.Minute)), // the 7-day window counts too
		"stale":   twoWindows("stale", 1, 1, now.Add(-StaleAfter-time.Minute)),
		"limited": twoWindows("limited", 50, 50, now.Add(-time.Minute)),
	}
	l := readings["limited"]
	l.LimitedSince, l.LimitedUntil = now.Add(-time.Minute), now.Add(time.Hour)
	readings["limited"] = l
	load := func(name string) (Reading, bool) { r, ok := readings[name]; return r, ok }

	pool := []string{"full", "none", "limited", "busy", "stale", "weekly", "quiet"}
	var got []string
	for _, c := range Rank(pool, load, now) {
		got = append(got, c.Account)
	}
	want := []string{"quiet", "busy", "none", "stale", "weekly", "full"}
	if !slices.Equal(got, want) {
		t.Errorf("Rank = %v, want %v", got, want)
	}
}

func TestRank_TiesKeepThePoolOrder(t *testing.T) {
	load := func(name string) (Reading, bool) { return twoWindows(name, 20, 20, now), true }
	for _, pool := range [][]string{{"b", "a", "c"}, {"c", "b", "a"}} {
		var got []string
		for _, c := range Rank(pool, load, now) {
			got = append(got, c.Account)
		}
		if !slices.Equal(got, pool) {
			t.Errorf("Rank(%v) = %v, want the pool order", pool, got)
		}
	}
}

func TestRank_ResetWindowCountsAsEmpty(t *testing.T) {
	r := twoWindows("a", 99, 10, now.Add(-time.Hour))
	r.FiveHour.ResetsAt = now.Add(-time.Minute)
	got := Rank([]string{"a"}, func(string) (Reading, bool) { return r, true }, now)
	if len(got) != 1 || got[0].Score != 10 || !got[0].Known {
		t.Errorf("Rank = %+v; want a score of 10 from the 7-day window", got)
	}
}

// The same error stands for a usage limit and for a busy server; the last reading tells, while it is
// recent (ADR 0086).
func TestReading_HasRoom(t *testing.T) {
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	later, before := now.Add(time.Hour), now.Add(-time.Minute)
	w := func(percent float64, resets time.Time) *Window {
		return &Window{UsedPercent: percent, ResetsAt: resets}
	}
	for name, tt := range map[string]struct {
		r    Reading
		want bool
	}{
		"room in both":        {Reading{ObservedAt: before, FiveHour: w(40, later), SevenDay: w(89, later)}, true},
		"the week is full":    {Reading{ObservedAt: before, FiveHour: w(40, later), SevenDay: w(90, later)}, false},
		"five hours are full": {Reading{ObservedAt: before, FiveHour: w(95, later), SevenDay: w(10, later)}, false},
		"full, but reset":     {Reading{ObservedAt: before, FiveHour: w(95, before)}, true},
		"an old reading":      {Reading{ObservedAt: now.Add(-31 * time.Minute), FiveHour: w(10, later)}, false},
		"no reading":          {Reading{}, false},
		"limited already":     {Reading{ObservedAt: before, FiveHour: w(10, later), LimitedSince: before}, false},
	} {
		if got := tt.r.HasRoom(now); got != tt.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestStore_Refusal(t *testing.T) {
	s := NewStore(t.TempDir())
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	if err := s.ClearRefused("one"); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.Load("one"); ok {
		t.Error("clearing nothing wrote a file")
	}
	for _, at := range []time.Time{now, now.Add(time.Hour)} { // each failed session says it again
		if err := s.MarkRefused("one", RefusedBilling, at); err != nil {
			t.Fatal(err)
		}
	}
	if r, _, _ := s.Load("one"); r.Refused != RefusedBilling || !r.RefusedSince.Equal(now) {
		t.Errorf("%+v", r)
	}
	if got := Rank([]string{"one", "two"}, func(a string) (Reading, bool) { r, ok, _ := s.Load(a); return r, ok }, now); len(got) != 1 || got[0].Account != "two" {
		t.Errorf("ranked %+v", got)
	}
	if err := s.ClearRefused("one"); err != nil {
		t.Fatal(err)
	}
	if r, _, _ := s.Load("one"); r.Refused != "" || !r.RefusedSince.IsZero() {
		t.Errorf("after clearing: %+v", r)
	}
}
