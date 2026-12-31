package cli

import (
	"context"
	"maps"
	"slices"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/workspace"
)

// syncNext ends a sync that left the machine in line with the profile with what to run
// next: sqd account login for each account the synced workspaces use that is not signed in,
// sqd account token for each whose token is not there or ended, else sqd doctor. Each installed agent is asked how its accounts are signed in, in parallel
// and with the doctor's deadline; an account whose answer cannot be read is not listed. JSON
// and quiet modes print no hint, so they ask nothing.
func (a *app) syncNext(ctx context.Context, m workspace.Machine, only string, installs map[string]agent.Install, signedOutTo *[]string) {
	if a.json || a.quiet {
		return
	}
	inUse := accountsInUse(m.Profile, only)
	needToken := a.warnTokens(ctx, m, inUse)
	var names []string
	for _, name := range inUse {
		acct := m.Profile.Accounts[name]
		if _, ok := installs[string(acct.Agent)]; ok && signsIn(acct) {
			names = append(names, name)
		}
	}
	signIns, err := a.signIns(ctx, m, names)
	if err != nil {
		return // only a hint is lost
	}
	var next, out []string
	for _, name := range names {
		if s := signIns[name]; s.known && !s.LoggedIn {
			next = append(next, "sqd account login "+name)
			out = append(out, name)
		}
	}
	if signedOutTo != nil {
		*signedOutTo = out
		return
	}
	for _, name := range needToken {
		next = append(next, "sqd account token "+name)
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
		for _, acct := range ws.AccountNames() {
			if _, ok := p.Accounts[acct]; ok {
				set[acct] = true
			}
		}
	}
	return slices.Sorted(maps.Keys(set))
}

// signsIn reports whether sqd account login signs the account in: not a Claude account with
// an API key or a token, which it gets from the secret store, nor Workload Identity
// Federation, set up in CI.
func signsIn(acct profile.Account) bool {
	switch {
	case acct.Auth == profile.AuthWIF:
		return false
	case acct.Auth.NeedsSecret() && acct.Agent == profile.AgentClaude:
		return false
	}
	return true
}
