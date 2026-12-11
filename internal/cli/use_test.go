package cli

import (
	"testing"
	"time"

	ratelimit "github.com/hoangthaininh/squadrn-cli/internal/usage"
)

func TestSpareAccount_LowestCountingFiveHourUse(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	reading := func(used float64, observed, resets time.Duration) ratelimit.Reading {
		return ratelimit.Reading{
			FiveHour:   &ratelimit.Window{UsedPercent: used, ResetsAt: now.Add(resets)},
			ObservedAt: now.Add(-observed),
		}
	}
	readings := map[string]ratelimit.Reading{
		"current": reading(1, time.Minute, time.Hour),
		"busy":    reading(70, time.Minute, time.Hour),
		"light":   reading(20, time.Minute, time.Hour),
		"tied":    reading(20, time.Minute, time.Hour),
		"stale":   reading(5, 6*time.Hour, time.Hour),
		"reset":   reading(99, 6*time.Hour, -time.Minute),
		"weekly":  {SevenDay: &ratelimit.Window{UsedPercent: 1}, ObservedAt: now},
	}
	load := func(name string) (ratelimit.Reading, bool) {
		r, ok := readings[name]
		return r, ok
	}
	tests := []struct {
		name     string
		pool     []string
		want     string
		wantUsed float64
		wantOK   bool
	}{
		{"lowest fresh", []string{"current", "busy", "light"}, "light", 20, true},
		{"tie goes to the earlier name", []string{"tied", "light"}, "light", 20, true},
		{"stale reading does not count", []string{"current", "stale", "busy"}, "busy", 70, true},
		{"a reset window counts as 0 even when old", []string{"busy", "reset"}, "reset", 0, true},
		{"current never suggested", []string{"current"}, "", 0, false},
		{"no reading", []string{"current", "unknown"}, "", 0, false},
		{"no 5-hour window", []string{"weekly"}, "", 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, used, ok := spareAccount(tt.pool, "current", load, now)
			if got != tt.want || used != tt.wantUsed || ok != tt.wantOK {
				t.Errorf("spareAccount = %q, %v, %v; want %q, %v, %v", got, used, ok, tt.want, tt.wantUsed, tt.wantOK)
			}
		})
	}
}
