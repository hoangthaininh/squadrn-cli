package agent

import (
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

func TestPaths_FollowTheDataLayout(t *testing.T) {
	d := xdg.Dirs{Data: "/d"}
	tests := map[string]string{
		Homes{Dirs: d}.Dir(profile.Account{Name: "acme-codex", Agent: profile.AgentCodex}): "/d/accounts/codex/acme-codex",
		SettingsFile(d, "acme"): "/d/workspaces/acme/settings.json",
		CoreDir(d, "1.0.0"):     "/d/core/1.0.0/plugins",
		ShimDir(d):              "/d/shims",
	}
	for got, want := range tests {
		if got != want {
			t.Errorf("path = %q, want %q", got, want)
		}
	}
	if v := Set("A", "b"); v.Value == nil || *v.Value != "b" || Unset("A").Value != nil {
		t.Error("Set or Unset built the wrong value")
	}
}
