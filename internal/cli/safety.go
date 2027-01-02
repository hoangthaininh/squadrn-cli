package cli

import (
	"context"
	"maps"
	"slices"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
)

// warnLowered names each workspace of next with fewer safety rules than in old, or that trusts its
// repositories from now on, after the diff
// the user is about to approve (ADR 0080). Without an old profile, or for a new workspace, the
// level compared with is full.
func (a *app) warnLowered(old, next *profile.Profile) {
	for _, name := range slices.Sorted(maps.Keys(next.Workspaces)) {
		from, to := profile.SafetyFull, next.Workspaces[name].SafetyLevel()
		if old != nil {
			from = old.Workspaces[name].SafetyLevel()
		}
		if to.Below(from) {
			a.printer().WarnLine(msg.Text("profile.safety_lowered", map[string]string{
				"workspace": name, "from": string(from), "to": string(to),
			}))
		}
		if next.Workspaces[name].Agent.TrustRepos && (old == nil || !old.Workspaces[name].Agent.TrustRepos) {
			a.printer().WarnLine(msg.Text("profile.repos_trusted", map[string]string{"workspace": name})) // ADR 0087
		}
	}
}

// profileAt reads the profile at a commit of dir, nil when there is none that can be read: what
// it held then counts as full.
func profileAt(ctx context.Context, dir, commit, home string) *profile.Profile {
	if commit == "" {
		return nil
	}
	data, err := gitOut(ctx, dir, "cat-file", "blob", commit+":squadrn.toml")
	if err != nil {
		return nil
	}
	p, err := profile.Parse([]byte(data), home, nil)
	if err != nil {
		return nil
	}
	return p
}
