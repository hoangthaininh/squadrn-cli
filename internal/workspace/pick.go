package workspace

import (
	"time"

	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/usage"
)

// How an account came to be the one in use, for sqd which (ADR 0046).
const (
	PickedDefault    = "default"     // the pool's default
	PickedByUse      = "use"         // picked with sqd use on this machine
	PickedLeastUsed  = "least_used"  // pick = "least-used", by a fresh reading
	PickedNoReading  = "no_reading"  // pick = "least-used", no account has a fresh reading below 90%
	PickedAllLimited = "all_limited" // pick = "least-used", every account is limited
)

// Picked is the account of an agent in a workspace and why.
type Picked struct {
	Account string
	By      string  // one of the Picked constants
	Score   float64 // the used percent that made it least used, with PickedLeastUsed
}

// Picked returns the account of agent a in ws and why; false when ws does not allow a. The
// account picked with sqd use wins while it is still in the pool. Otherwise, with pick =
// "least-used", the Claude pool is ranked by usage.Rank from the readings and the time read
// when m was loaded, so every call for one run gives the same account (INV-1).
func (m Machine) Picked(ws profile.Workspace, a profile.Agent) (Picked, bool) {
	pool := ws.Pool(a)
	if len(pool) == 0 { // a workspace built in code may name the default alone
		dflt := ws.Claude
		if a == profile.AgentCodex {
			dflt = ws.Codex
		}
		if dflt == "" {
			return Picked{}, false
		}
		pool = []string{dflt}
	}
	if name, ok := m.Selected(ws, a); ok {
		return Picked{Account: name, By: PickedByUse}, true
	}
	if a != profile.AgentClaude || ws.Pick != profile.PickLeastUsed || len(pool) == 1 {
		return Picked{Account: pool[0], By: PickedDefault}, true
	}
	ranked := usage.Rank(pool, func(name string) (usage.Reading, bool) {
		r, ok := m.Readings[name]
		return r, ok
	}, m.now())
	switch {
	case len(ranked) == 0:
		return Picked{Account: pool[0], By: PickedAllLimited}, true
	case ranked[0].Known && ranked[0].Score < usage.RoomBelow:
		return Picked{Account: ranked[0].Account, By: PickedLeastUsed, Score: ranked[0].Score}, true
	}
	return Picked{Account: ranked[0].Account, By: PickedNoReading}, true
}

func (m Machine) now() time.Time {
	if m.Now.IsZero() {
		return time.Now()
	}
	return m.Now
}

// withReadings reads into m the rate-limit readings of every account a workspace with pick
// = "least-used" may pick, and the time to rank them at. Nothing is read for a profile
// that does not use the key, so the shim costs the same as before for it. A reading that
// cannot be read counts as none: it is only a cache, and must never stop an agent.
func withReadings(m Machine) Machine {
	store := usage.NewStore(m.Dirs.State)
	for _, ws := range m.Profile.Workspaces {
		if ws.Pick != profile.PickLeastUsed {
			continue
		}
		for _, name := range ws.ClaudePool {
			if _, done := m.Readings[name]; done {
				continue
			}
			if r, ok, err := store.Load(name); err == nil && ok {
				if m.Readings == nil {
					m.Readings = map[string]usage.Reading{}
				}
				m.Readings[name] = r
			}
		}
		if m.Now.IsZero() {
			m.Now = time.Now()
		}
	}
	return m
}
