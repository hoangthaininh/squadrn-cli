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
	Known   bool    // whether a fresh reading gave the score
}

// Rank orders the accounts of pool from the one to pick first (ADR 0046): accounts with a
// fresh reading below RoomBelow, lowest score first, then accounts with no fresh reading,
// then accounts with a fresh reading at RoomBelow or more, lowest first. Ties keep the order
// of the pool. An account limited at now is left out. reading returns an account's stored
// reading, ok false when it has none. The same readings at the same now give the same order.
func Rank(pool []string, reading func(string) (Reading, bool), now time.Time) []Candidate {
	out := make([]Candidate, 0, len(pool))
	for _, name := range pool {
		c := Candidate{Account: name}
		if r, ok := reading(name); ok {
			if _, limited := r.Limited(now); limited {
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

// score is the higher used percent of r's windows at now, and whether r is fresh enough and
// holds a window to say.
func score(r Reading, now time.Time) (float64, bool) {
	if !r.Fresh(now) || r.Empty() {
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
