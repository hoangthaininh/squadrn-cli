package cli

import (
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"github.com/hoangthaininh/squadrn-cli/internal/config"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	ratelimit "github.com/hoangthaininh/squadrn-cli/internal/usage" // the name usage is taken by usage()
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

func (a *app) newUsageCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "usage",
		Short:   msg.Text("help.usage.short", nil),
		Example: msg.Text("help.usage.examples", nil),
		Args:    unknownCommand,
		RunE: func(*cobra.Command, []string) error {
			return a.runUsage(time.Now())
		},
	}
	a.jsonFlag(cmd)
	return cmd
}

// runUsage lists every account of the approved profile with the last rate-limit reading its
// status line recorded (ADR 0039). Nothing is asked of a provider: a reading is as fresh as
// the account's last session, and Codex accounts have none.
func (a *app) runUsage(now time.Time) error {
	m, err := a.machine()
	if err != nil {
		return err
	}
	home, err := xdg.Home(a.getenv)
	if err != nil {
		return msg.New("state.no_home", nil)
	}
	cfg, err := config.Load(filepath.Join(m.Dirs.Config, config.FileName), home)
	if err != nil {
		return err
	}
	readings, err := ratelimit.NewStore(m.Dirs.State).All()
	if err != nil {
		return err
	}
	names := slices.Sorted(maps.Keys(m.Profile.Accounts))
	p := a.printer()
	if a.json {
		list := make([]map[string]any, 0, len(names))
		for _, name := range names {
			acct := m.Profile.Accounts[name]
			entry := map[string]any{"name": name, "agent": acct.Agent, "observed_at": nil, "fresh": false,
				"five_hour": nil, "seven_day": nil, "limited": false, "limited_until": nil, "refused": nil}
			if r, ok := readings[name]; ok && acct.Agent == profile.AgentClaude {
				if !r.ObservedAt.IsZero() {
					entry["observed_at"] = r.ObservedAt.UTC().Format(time.RFC3339)
				}
				entry["fresh"] = r.Fresh(now)
				entry["five_hour"] = windowJSON(r.FiveHour, now)
				entry["seven_day"] = windowJSON(r.SevenDay, now)
				entry["limited"], entry["limited_until"] = limitJSON(r, now)
				entry["refused"] = refusedJSON(r)
			}
			list = append(list, entry)
		}
		return p.JSON(a.command, map[string]any{"usage_warn": cfg.UsageWarn, "accounts": list}, nil)
	}
	none := msg.Text("field.none", nil)
	rows := make([][]string, 0, len(names))
	for _, name := range names {
		acct := m.Profile.Accounts[name]
		r, ok := readings[name]
		if !ok || acct.Agent != profile.AgentClaude {
			rows = append(rows, []string{name, string(acct.Agent), none, none, none, msg.Text("usage.no_reading", nil)})
			continue
		}
		resets := none
		if w := r.FiveHour; w != nil && !w.ResetsAt.IsZero() && !w.Reset(now) {
			resets = clock(w.ResetsAt, now)
		}
		if text, limited := limitCell(r, now); limited {
			resets = text
		}
		observed := msg.Text("usage.no_reading", nil)
		if !r.ObservedAt.IsZero() {
			observed = ago(now.Sub(r.ObservedAt))
			if !r.Fresh(now) {
				observed = msg.Text("usage.observed.stale", map[string]string{"when": observed})
			}
		}
		rows = append(rows, []string{name, string(acct.Agent), windowCell(r.FiveHour, now, none), windowCell(r.SevenDay, now, none), resets, observed})
	}
	p.Table([]string{
		msg.Text("field.account_column", nil), msg.Text("field.agent", nil), msg.Text("field.five_hour", nil),
		msg.Text("field.seven_day", nil), msg.Text("field.resets", nil), msg.Text("field.observed", nil),
	}, rows)
	return nil
}

// windowJSON is a window as sqd usage --json shows it: used_percent at now, 0 once reset.
func windowJSON(w *ratelimit.Window, now time.Time) any {
	if w == nil {
		return nil
	}
	var resets any
	if !w.ResetsAt.IsZero() {
		resets = w.ResetsAt.UTC().Format(time.RFC3339)
	}
	return map[string]any{"used_percent": w.UsedAt(now), "resets_at": resets, "reset": w.Reset(now)}
}

// limitJSON is whether r's account is limited at now, and until when as RFC 3339 UTC, nil
// when not limited or the end is not known (ADR 0046).
func limitJSON(r ratelimit.Reading, now time.Time) (bool, any) {
	until, limited := r.Limited(now)
	if !limited || until.IsZero() {
		return limited, nil
	}
	return true, until.UTC().Format(time.RFC3339)
}

// refusedJSON is why and since when Claude Code refuses r's account, nil when it does not (ADR 0086).
func refusedJSON(r ratelimit.Reading) any {
	if r.Refused == "" {
		return nil
	}
	return map[string]any{"reason": r.Refused, "since": r.RefusedSince.UTC().Format(time.RFC3339)}
}

// limitCell says what keeps r's account from working at now: that it is refused, or "limited until 17:40",
// or "limited" when the end is not known. ok is false when nothing does.
func limitCell(r ratelimit.Reading, now time.Time) (string, bool) {
	if r.Refused != "" {
		return msg.Text("usage.refused", map[string]string{"reason": r.RefusedWhy()}), true
	}
	until, limited := r.Limited(now)
	switch {
	case !limited:
		return "", false
	case until.IsZero():
		return msg.Text("usage.limited", nil), true
	}
	return msg.Text("usage.limited_until", map[string]string{"time": clock(until, now)}), true
}

// windowCell is a window's column of the table: "87%", "0% (reset)" once it started over.
func windowCell(w *ratelimit.Window, now time.Time, none string) string {
	switch {
	case w == nil:
		return none
	case w.Reset(now):
		return msg.Text("usage.reset", map[string]string{"percent": "0"})
	}
	return msg.Text("usage.percent", map[string]string{"percent": percent(w.UsedPercent)})
}

// clock shows t in local time: the time of day when it is within a day of now, else the
// date too.
func clock(t, now time.Time) string {
	t = t.Local()
	if t.Sub(now) < 24*time.Hour {
		return t.Format("15:04")
	}
	return t.Format("Jan 2 15:04")
}

// ago shows how long ago something was observed, in its largest whole unit.
func ago(d time.Duration) string {
	switch {
	case d < time.Minute:
		return msg.Text("usage.observed.now", nil)
	case d < time.Hour:
		return msg.Text("usage.observed.minutes", map[string]string{"count": strconv.Itoa(int(d / time.Minute))})
	case d < 24*time.Hour:
		return msg.Text("usage.observed.hours", map[string]string{"count": strconv.Itoa(int(d / time.Hour))})
	}
	return msg.Text("usage.observed.days", map[string]string{"count": strconv.Itoa(int(d / (24 * time.Hour)))})
}
