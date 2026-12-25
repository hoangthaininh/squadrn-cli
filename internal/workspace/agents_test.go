package workspace

import (
	"slices"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/compat"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// profile.Agents is the one list of agents: each has an adapter of its name, an entry in
// compat, and an account variable that its adapter sets to the account's folder.
func TestAgents_EachIsComplete(t *testing.T) {
	m := Machine{Profile: &profile.Profile{}, Dirs: xdg.Dirs{Data: "/data"}, Host: agent.Host{Home: "/home/jane"}}
	if len(xdg.AccountVars) != len(profile.Agents()) {
		t.Errorf("xdg.AccountVars has %d agents, profile.Agents %d", len(xdg.AccountVars), len(profile.Agents()))
	}
	for _, a := range profile.Agents() {
		ad := m.Adapter(a)
		if ad == nil || ad.Name() != string(a) {
			t.Errorf("%s: no adapter of that name", a)
			continue
		}
		if c, ok := compat.For(string(a)); !ok || c.MinVersion == "" || c.InstallURL == "" {
			t.Errorf("%s: incomplete in agents.toml: %+v", a, c)
		}
		acct := profile.Account{Name: "x", Agent: a, Auth: profile.AuthSubscription}
		sets := slices.ContainsFunc(ad.Env(acct, profile.Workspace{}), func(v agent.EnvVar) bool {
			return v.Name == agent.AccountVar(a) && v.Value != nil && *v.Value == agent.AccountDir(m.Dirs, acct)
		})
		if !sets {
			t.Errorf("%s: the adapter does not set %q to the account's folder", a, agent.AccountVar(a))
		}
	}
}
