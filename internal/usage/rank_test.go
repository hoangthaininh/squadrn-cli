package usage

import (
	"slices"
	"testing"
	"time"
)

var rankNow = time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC)

// usedWindow is used percent of a window that starts over after reset, negative when it has.
func usedWindow(used float64, reset time.Duration) *Window {
	return &Window{UsedPercent: used, ResetsAt: rankNow.Add(reset)}
}

func TestRank(t *testing.T) {
	const day = 24 * time.Hour
	readings := map[string]Reading{
		"busy":  {FiveHour: usedWindow(80, time.Hour), SevenDay: usedWindow(40, 3*day), ObservedAt: rankNow},
		"light": {FiveHour: usedWindow(20, time.Hour), SevenDay: usedWindow(30, 3*day), ObservedAt: rankNow},
		// Room in the 5-hour window, none in the week.
		"week-full": {FiveHour: usedWindow(5, time.Hour), SevenDay: usedWindow(99, 3*day), ObservedAt: rankNow},
		// Not used since yesterday: its 5-hour window started over, the week still counts.
		"idle":      {FiveHour: usedWindow(90, -20*time.Hour), SevenDay: usedWindow(33, 3*day), ObservedAt: rankNow.Add(-day)},
		"idle-full": {FiveHour: usedWindow(10, -20*time.Hour), SevenDay: usedWindow(97, 3*day), ObservedAt: rankNow.Add(-day)},
		// Old, and its 5-hour window has not started over: anything may have happened since.
		"stale":       {FiveHour: usedWindow(1, time.Hour), ObservedAt: rankNow.Add(-6 * time.Hour)},
		"weekly-only": {SevenDay: usedWindow(10, 3*day), ObservedAt: rankNow},
		"limited":     {FiveHour: usedWindow(1, time.Hour), ObservedAt: rankNow, LimitedSince: rankNow},
	}
	load := func(name string) (Reading, bool) {
		r, ok := readings[name]
		return r, ok
	}
	for _, tt := range []struct {
		name  string
		pool  []string
		order []string
		next  string // from busy
		spare string
	}{
		{"the fuller window decides", []string{"busy", "week-full", "light"}, []string{"light", "busy", "week-full"}, "light", "light"},
		{"an idle account counts by its week", []string{"busy", "idle"}, []string{"idle", "busy"}, "idle", "idle"},
		{"an idle account with a full week goes last", []string{"idle-full", "busy", "stale"}, []string{"busy", "stale", "idle-full"}, "stale", ""},
		{"nothing known is no spare, but better than nothing", []string{"busy", "never"}, []string{"busy", "never"}, "never", ""},
		{"nearly full is no spare either", []string{"busy", "week-full"}, []string{"busy", "week-full"}, "week-full", ""},
		{"a weekly window alone counts", []string{"busy", "weekly-only"}, []string{"weekly-only", "busy"}, "weekly-only", "weekly-only"},
		{"limited is left out", []string{"busy", "limited"}, []string{"busy"}, "", ""},
		{"a tie keeps the pool's order", []string{"never", "busy", "stale"}, []string{"busy", "never", "stale"}, "never", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var order []string
			for _, c := range Rank(tt.pool, load, rankNow) {
				order = append(order, c.Account)
			}
			if !slices.Equal(order, tt.order) {
				t.Errorf("Rank = %q, want %q", order, tt.order)
			}
			if c, ok := Next(tt.pool, "busy", load, rankNow); c.Account != tt.next || ok != (tt.next != "") {
				t.Errorf("Next = %+v, %v; want %q", c, ok, tt.next)
			}
			if c, ok := Spare(tt.pool, "busy", load, rankNow); c.Account != tt.spare || ok != (tt.spare != "") {
				t.Errorf("Spare = %+v, %v; want %q", c, ok, tt.spare)
			}
		})
	}
}
