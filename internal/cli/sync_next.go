package cli

import (
	"context"
	"maps"
	"slices"
	"sync"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/workspace"
)

// syncNext ends a sync that left the machine in line with the profile with what to run
// next: sqd account login for each account the synced workspaces use that is not signed in,
// else sqd doctor. Each installed agent is asked how its accounts are signed in, in parallel
// and with the doctor's deadline; an account whose answer cannot be read is not listed. JSON
// and quiet modes print no hint, so they ask nothing.
func (a *app) syncNext(ctx context.Context, m workspace.Machine, only string, installs map[string]agent.Install, signedOutTo *[]string) {
	if a.json || a.quiet {
		return
	}
	names := accountsInUse(m.Profile, only)
	signedOut := make([]bool, len(names))
	done := a.printer().Progress(msg.Text("sync.progress_signin", nil))
	var wg sync.WaitGroup
	for i, name := range names {
		acct := m.Profile.Accounts[name]
		if _, ok := installs[string(acct.Agent)]; !ok || !signsIn(acct) {
			continue
		}
		ad := m.Adapters()[0]
		if acct.Agent == profile.AgentCodex {
			ad = m.Adapters()[1]
		}
		wg.Go(func() {
			ctx, cancel := context.WithTimeout(ctx, doctorTimeout)
			defer cancel()
			st, err := ad.Status(ctx, acct)
			signedOut[i] = err == nil && !st.LoggedIn
		})
	}
	wg.Wait()
	done()
	var next, out []string
	for i, name := range names {
		if signedOut[i] {
			next = append(next, "sqd account login "+name)
			out = append(out, name)
		}
	}
	if signedOutTo != nil {
		*signedOutTo = out
		return
	}
	if len(next) == 0 {
		next = []string{"sqd doctor"}
	}
	a.printer().NextSteps(next)
}

// accountsInUse are the accounts the workspaces in scope name, sorted: every workspace, or
// only the one named.
func accountsInUse(p *profile.Profile, only string) []string {
	set := map[string]bool{}
	for name, ws := range p.Workspaces {
		if only != "" && name != only {
			continue
		}
		for _, acct := range slices.Concat(ws.ClaudePool, ws.CodexPool) {
			if _, ok := p.Accounts[acct]; ok {
				set[acct] = true
			}
		}
	}
	return slices.Sorted(maps.Keys(set))
}

// signsIn reports whether sqd account login signs the account in: not a Claude account with
// an API key, which sync hands the key, nor Workload Identity Federation, set up in CI.
func signsIn(acct profile.Account) bool {
	switch {
	case acct.Auth == profile.AuthWIF:
		return false
	case acct.Auth == profile.AuthAPIKey && acct.Agent == profile.AgentClaude:
		return false
	}
	return true
}
