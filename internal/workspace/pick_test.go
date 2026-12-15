package workspace

import (
	"testing"
	"time"

	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
	"github.com/hoangthaininh/squadrn-cli/internal/usage"
)

const leastUsedPool = `
[account.spare-claude]
agent = "claude"
plan  = "max"
auth  = "subscription"
[workspace.acme]
dir = "~/acme"
claude = ["acme-claude", "spare-claude"]
codex = "acme-codex"
pick = "least-used"
`

var pickNow = time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)

func readingAt(account string, five float64, observed time.Time) usage.Reading {
	return usage.Reading{Account: account, Agent: "claude", ObservedAt: observed,
		FiveHour: &usage.Window{UsedPercent: five, ResetsAt: pickNow.Add(time.Hour)}}
}

func TestPicked_LeastUsed(t *testing.T) {
	m := load(t, t.TempDir(), leastUsedPool)
	m.Now = pickNow
	ws := m.Profile.Workspaces["acme"]
	fresh := pickNow.Add(-time.Minute)
	limited := readingAt("acme-claude", 10, fresh)
	limited.LimitedSince, limited.LimitedUntil = fresh, pickNow.Add(time.Hour)
	limitedSpare := readingAt("spare-claude", 5, fresh)
	limitedSpare.LimitedSince = fresh
	tests := []struct {
		name      string
		readings  map[string]usage.Reading
		selection state.Selection
		want, by  string
	}{
		{"no readings: the default", nil, nil, "acme-claude", PickedNoReading},
		{"the spare has more room", map[string]usage.Reading{"acme-claude": readingAt("acme-claude", 60, fresh), "spare-claude": readingAt("spare-claude", 20, fresh)}, nil, "spare-claude", PickedLeastUsed},
		{"a tie keeps the pool order", map[string]usage.Reading{"acme-claude": readingAt("acme-claude", 20, fresh), "spare-claude": readingAt("spare-claude", 20, fresh)}, nil, "acme-claude", PickedLeastUsed},
		{"only the spare is known", map[string]usage.Reading{"spare-claude": readingAt("spare-claude", 50, fresh)}, nil, "spare-claude", PickedLeastUsed},
		{"a stale reading does not count", map[string]usage.Reading{"spare-claude": readingAt("spare-claude", 1, pickNow.Add(-6*time.Hour))}, nil, "acme-claude", PickedNoReading},
		{"the default is limited", map[string]usage.Reading{"acme-claude": limited}, nil, "spare-claude", PickedNoReading},
		{"every account is limited", map[string]usage.Reading{"acme-claude": limited, "spare-claude": limitedSpare}, nil, "acme-claude", PickedAllLimited},
		{"sqd use wins", map[string]usage.Reading{"acme-claude": readingAt("acme-claude", 60, fresh), "spare-claude": readingAt("spare-claude", 20, fresh)}, state.Selection{"acme": {"claude": "acme-claude"}}, "acme-claude", PickedByUse},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m.Readings, m.Selection = tt.readings, tt.selection
			p, ok := m.Picked(ws, profile.AgentClaude)
			if !ok || p.Account != tt.want || p.By != tt.by {
				t.Errorf("Picked = %+v, %v; want %s by %s", p, ok, tt.want, tt.by)
			}
			if acct, _ := m.Account(ws, profile.AgentClaude); acct.Name != tt.want {
				t.Errorf("Account = %s, want %s", acct.Name, tt.want)
			}
		})
	}
	// Codex keeps its default whatever the key says.
	if p, _ := m.Picked(ws, profile.AgentCodex); p.Account != "acme-codex" || p.By != PickedDefault {
		t.Errorf("codex Picked = %+v", p)
	}
}

func TestPicked_ManualIgnoresReadings(t *testing.T) {
	m := load(t, t.TempDir(), pool)
	m.Now = pickNow
	m.Readings = map[string]usage.Reading{"acme-claude": readingAt("acme-claude", 99, pickNow), "spare-claude": readingAt("spare-claude", 1, pickNow)}
	if p, _ := m.Picked(m.Profile.Workspaces["acme"], profile.AgentClaude); p.Account != "acme-claude" || p.By != PickedDefault {
		t.Errorf("Picked = %+v; want the default", p)
	}
}

func TestWithReadings_ReadsOnlyForLeastUsed(t *testing.T) {
	state := t.TempDir()
	store := usage.NewStore(state)
	for _, name := range []string{"acme-claude", "spare-claude", "home-claude"} {
		if _, err := store.Record(readingAt(name, 10, time.Now())); err != nil {
			t.Fatal(err)
		}
	}
	m := load(t, t.TempDir(), pool)
	m.Dirs.State = state
	if got := withReadings(m); got.Readings != nil || !got.Now.IsZero() {
		t.Errorf("manual pools read %v at %v", got.Readings, got.Now)
	}
	m = load(t, t.TempDir(), leastUsedPool)
	m.Dirs.State = state
	got := withReadings(m)
	if len(got.Readings) != 2 || got.Now.IsZero() {
		t.Errorf("Readings = %v, Now %v; want the two accounts of the pool", got.Readings, got.Now)
	}
	if _, ok := got.Readings["home-claude"]; ok {
		t.Error("read an account outside every least-used pool")
	}
}
