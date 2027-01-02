// Package usage keeps the rate-limit readings Claude Code hands the status line, one file per
// account, so sqd usage can show every account side by side (ADR 0039). Nothing here asks
// a provider: a reading is only as fresh as the account's last session.
package usage

import (
	"encoding/json"
	"math"
	"slices"
	"time"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

// StaleAfter is how old a reading may be before it stops counting: past a whole 5-hour
// window, the account may have been used elsewhere since.
const StaleAfter = 5 * time.Hour

// Window is one rate-limit window: how much of it is used and when it starts over.
type Window struct {
	UsedPercent float64   `json:"used_percent"`
	ResetsAt    time.Time `json:"resets_at"` // zero when Claude Code did not say
}

// Reset reports whether the window has started over by now, so its use counts as 0%.
func (w Window) Reset(now time.Time) bool {
	return !w.ResetsAt.IsZero() && !now.Before(w.ResetsAt)
}

// UsedAt is the percent used at now: 0 once the window has reset.
func (w Window) UsedAt(now time.Time) float64 {
	if w.Reset(now) {
		return 0
	}
	return w.UsedPercent
}

// Reading is what one status line update showed for an account.
type Reading struct {
	Account    string    `json:"account"`
	Agent      string    `json:"agent"`
	FiveHour   *Window   `json:"five_hour,omitempty"`
	SevenDay   *Window   `json:"seven_day,omitempty"`
	ObservedAt time.Time `json:"observed_at"` // zero when the account was marked limited before any reading

	// LimitedSince is when a session of the account stopped on a rate limit (ADR 0046), and
	// LimitedUntil the reset that ends it, zero when no reading told. A file written before
	// these fields reads as not limited.
	LimitedSince time.Time `json:"limited_since,omitzero"`
	LimitedUntil time.Time `json:"limited_until,omitzero"`

	// Refused is the error of Claude Code for an account it no longer lets in, one of the Refused
	// constants, and RefusedSince when it came (ADR 0086). The next turn that succeeds ends it.
	Refused      string    `json:"refused,omitempty"`
	RefusedSince time.Time `json:"refused_since,omitzero"`
}

// Why Claude Code refuses an account, as its StopFailure hook names it (Hooks, "StopFailure input").
const (
	RefusedOrganization = "oauth_org_not_allowed" // the plan ended, or the person has no seat
	RefusedOnHold       = "account_on_hold"
	RefusedBilling      = "billing_error"
	RefusedSignIn       = "authentication_failed"
)

// Refusal reports whether err, the error of a StopFailure, is about the account and not the turn.
func Refusal(err string) bool {
	return slices.Contains([]string{RefusedOrganization, RefusedOnHold, RefusedBilling, RefusedSignIn}, err)
}

// RefusedWhy says in words why Claude Code refuses r's account.
func (r Reading) RefusedWhy() string {
	switch r.Refused {
	case RefusedOrganization:
		return msg.Text("usage.reason.organization", nil)
	case RefusedOnHold:
		return msg.Text("usage.reason.on_hold", nil)
	case RefusedBilling:
		return msg.Text("usage.reason.billing", nil)
	}
	return msg.Text("usage.reason.sign_in", nil)
}

// busyReading is how old a reading may be to say that a rate limit is not the account's own. The status
// line records one after every message.
const busyReading = 30 * time.Minute

// HasRoom reports whether r, read just before now, leaves room in every window. Claude Code gives the
// same error for a usage limit and for a server that is busy, so this tells them apart (ADR 0086).
func (r Reading) HasRoom(now time.Time) bool {
	if _, limited := r.Limited(now); limited || r.Empty() || now.Sub(r.ObservedAt) > busyReading {
		return false
	}
	used, known := score(r, now)
	return known && used < RoomBelow
}

// Limited reports whether the account is limited at now, and until when; until is zero when
// the end is not known. A limit with no known end lasts at most StaleAfter, by which time
// the 5-hour window has started over, unless a later reading ends it sooner (Store.Record).
func (r Reading) Limited(now time.Time) (until time.Time, limited bool) {
	switch {
	case r.LimitedSince.IsZero():
		return time.Time{}, false
	case !r.LimitedUntil.IsZero():
		return r.LimitedUntil, now.Before(r.LimitedUntil)
	}
	return time.Time{}, now.Sub(r.LimitedSince) < StaleAfter
}

// Which windows a limit is blamed on, for the notification.
const (
	FiveHour = "five_hour"
	SevenDay = "seven_day"
)

// limitEnd is the reset that ends a limit hit at now, and the window it belongs to: the
// latest reset of the windows that are full, or with none full, the reset of the fullest
// window, as the reading may be a little behind. Both are empty when no window that has not
// started over says.
func (r Reading) limitEnd(now time.Time) (until time.Time, window string) {
	type named struct {
		name string
		w    *Window
	}
	var full, open []named
	for _, n := range []named{{FiveHour, r.FiveHour}, {SevenDay, r.SevenDay}} {
		if n.w == nil || n.w.Reset(now) {
			continue
		}
		open = append(open, n)
		if n.w.UsedPercent >= 100 {
			full = append(full, n)
		}
	}
	pick := full
	if len(pick) == 0 {
		for _, n := range open { // the fullest; the 5-hour window wins a tie, as it is listed first
			if len(pick) == 0 || n.w.UsedPercent > pick[0].w.UsedPercent {
				pick = []named{n}
			}
		}
	}
	for _, n := range pick {
		if window == "" || n.w.ResetsAt.After(until) {
			until, window = n.w.ResetsAt, n.name
		}
	}
	return until, window
}

// maxUsed is the highest percent used of r's windows at its own time.
func (r Reading) maxUsed() float64 {
	used := 0.0
	for _, w := range []*Window{r.FiveHour, r.SevenDay} {
		if w != nil {
			used = math.Max(used, w.UsedAt(r.ObservedAt))
		}
	}
	return used
}

// carryLimit is r with the limit old holds, unless r ends it: a later reading with other
// values and room in every window means the account was used again since. A reading with
// the same values is only the status line showing the last answer again after the failure.
func carryLimit(old, r Reading) Reading {
	r.Refused, r.RefusedSince = old.Refused, old.RefusedSince // the status line shows no turn that succeeded
	if old.LimitedSince.IsZero() {
		return r
	}
	if _, limited := old.Limited(r.ObservedAt); !limited {
		return r
	}
	if r.ObservedAt.After(old.LimitedSince) && !old.sameWindows(r) && r.maxUsed() < 100 {
		return r
	}
	r.LimitedSince, r.LimitedUntil = old.LimitedSince, old.LimitedUntil
	return r
}

// Fresh reports whether the reading is recent enough to count at now.
func (r Reading) Fresh(now time.Time) bool {
	return now.Sub(r.ObservedAt) <= StaleAfter
}

// Empty reports whether the reading holds no window.
func (r Reading) Empty() bool { return r.FiveHour == nil && r.SevenDay == nil }

// sameWindows reports whether r and o hold the same values.
func (r Reading) sameWindows(o Reading) bool {
	return sameWindow(r.FiveHour, o.FiveHour) && sameWindow(r.SevenDay, o.SevenDay)
}

func sameWindow(a, b *Window) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.UsedPercent == b.UsedPercent && a.ResetsAt.Equal(b.ResetsAt)
}

// FromStatusLine reads the 5-hour and 7-day windows of the session JSON Claude Code writes
// to the status line command (Customize your status line, "Available data"). ok is false
// when the input is not JSON or holds neither window: rate_limits comes only for some plans
// and after the first response, and each window may be absent on its own. Each part is read
// on its own, so a value of an unexpected shape drops that window, not the whole input.
func FromStatusLine(data []byte, account string, now time.Time) (Reading, bool) {
	var s struct {
		RateLimits json.RawMessage `json:"rate_limits"`
	}
	var limits struct {
		FiveHour json.RawMessage `json:"five_hour"`
		SevenDay json.RawMessage `json:"seven_day"`
	}
	if json.Unmarshal(data, &s) != nil || json.Unmarshal(s.RateLimits, &limits) != nil {
		return Reading{}, false
	}
	r := Reading{
		Account:    account,
		Agent:      "claude",
		FiveHour:   window(limits.FiveHour),
		SevenDay:   window(limits.SevenDay),
		ObservedAt: now.UTC().Truncate(time.Second),
	}
	return r, !r.Empty()
}

// window is raw as a Window, or nil when it is absent or its percentage is not a number
// from 0 to 100. A resets_at that is not a positive number leaves ResetsAt zero.
func window(raw json.RawMessage) *Window {
	var w struct {
		UsedPercentage any `json:"used_percentage"`
		ResetsAt       any `json:"resets_at"`
	}
	if json.Unmarshal(raw, &w) != nil {
		return nil
	}
	pct, ok := w.UsedPercentage.(float64)
	if !ok || math.IsNaN(pct) || pct < 0 || pct > 100 {
		return nil
	}
	out := &Window{UsedPercent: pct}
	if sec, ok := w.ResetsAt.(float64); ok && sec > 0 && sec < 1<<40 {
		out.ResetsAt = time.Unix(int64(sec), 0).UTC()
	}
	return out
}
