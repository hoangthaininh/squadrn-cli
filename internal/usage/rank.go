package usage

import (
	"cmp"
	"math"
	"slices"
	"time"
)

// RoomBelow is the score under which an account with a fresh reading is picked before an
// account with none (ADR 0046).
const RoomBelow = 90

// Candidate is an account of a pool as Rank orders it.
type Candidate struct {
	Account string
	Score   float64 // the higher used percent of its windows at now; 0 when not Known
	Known   bool    // whether a reading that still counts gave the score
}

// Next is the account of pool to switch to from current, the first of Rank that is not it; ok
// is false when every other account is limited or refused, or there is none. Everything that says where to
// go once an account has run out uses it (ADR 0063).
func Next(pool []string, current string, reading func(string) (Reading, bool), now time.Time) (Candidate, bool) {
	for _, c := range Rank(pool, reading, now) {
		if c.Account != current {
			return c, true
		}
	}
	return Candidate{}, false
}

// Spare is Next when it is known to have room, for a suggestion made while current still
// works: an account nothing is known of, or a nearly full one, is not worth leaving it for
// (ADR 0063).
func Spare(pool []string, current string, reading func(string) (Reading, bool), now time.Time) (Candidate, bool) {
	c, ok := Next(pool, current, reading, now)
	if !ok || !c.Known || c.Score >= RoomBelow {
		return Candidate{}, false
	}
	return c, true
}

// Rank orders the accounts of pool from the one to pick first (ADR 0046): accounts whose
// reading counts and is below RoomBelow, lowest score first, then accounts nothing is known
// of, then accounts at RoomBelow or more, lowest first. Ties keep the order of the pool. An
// account limited at now, or refused, is left out. reading returns an account's stored reading, ok false
// when it has none. The same readings at the same now give the same order.
func Rank(pool []string, reading func(string) (Reading, bool), now time.Time) []Candidate {
	out := make([]Candidate, 0, len(pool))
	for _, name := range pool {
		c := Candidate{Account: name}
		if r, ok := reading(name); ok {
			if _, limited := r.Limited(now); limited || r.Refused != "" {
				continue
			}
			c.Score, c.Known = score(r, now)
		}
		out = append(out, c)
	}
	slices.SortStableFunc(out, func(a, b Candidate) int {
		if c := cmp.Compare(tier(a), tier(b)); c != 0 {
			return c
		}
		return cmp.Compare(a.Score, b.Score)
	})
	return out
}

// score is the higher used percent of r's windows at now, and whether r says enough to
// count: it is fresh, or its 5-hour window has started over since. The second is an account left
// alone for a while: nothing of that window is used as far as this machine knows, and its week
// is at least as full as it was (ADR 0063).
func score(r Reading, now time.Time) (float64, bool) {
	if r.Empty() || !r.Fresh(now) && (r.FiveHour == nil || !r.FiveHour.Reset(now)) {
		return 0, false
	}
	used := 0.0
	for _, w := range []*Window{r.FiveHour, r.SevenDay} {
		if w != nil {
			used = math.Max(used, w.UsedAt(now))
		}
	}
	return used, true
}

func tier(c Candidate) int {
	switch {
	case c.Known && c.Score < RoomBelow:
		return 0
	case !c.Known:
		return 1
	}
	return 2
}
