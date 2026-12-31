package agent

import (
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

func TestHomes(t *testing.T) {
	h := Homes{Dirs: xdg.Dirs{Data: "/d"}}
	for _, ag := range profile.Agents() {
		a := profile.Account{Name: "acme", Agent: ag}
		if want := "/d/accounts/" + string(ag) + "/acme"; h.Own(a) != want || h.Dir(a) != want {
			t.Errorf("Own = %q, Dir = %q, want %q", h.Own(a), h.Dir(a), want)
		}
		if name, ok := h.Named(ag, h.Dir(a)+"/"); !ok || name != "acme" {
			t.Errorf("Named(%s, its folder) = %q, %v", ag, name, ok)
		}
	}
	for _, dir := range []string{"", "/home/you/.claude", "/d/accounts/codex/acme", "/d/accounts/claude", "/d/accounts/claude/acme/projects"} {
		if name, ok := h.Named(profile.AgentClaude, dir); ok {
			t.Errorf("Named(claude, %q) = %q, want none", dir, name)
		}
	}
}
