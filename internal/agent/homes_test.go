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

// The adopted account uses ~/.claude, and every other answer about it stays: what squadrn may
// delete is still its own folder (ADR 0079).
func TestHomes_Adopted(t *testing.T) {
	h := Homes{Dirs: xdg.Dirs{Data: "/d"}, Home: "/home/you", Adopted: "acme"}
	a := profile.Account{Name: "acme", Agent: profile.AgentClaude}
	if h.Dir(a) != "/home/you/.claude" || h.Own(a) != "/d/accounts/claude/acme" || h.Outside(a) != "/d/accounts/claude/acme/outside.json" {
		t.Errorf("Dir = %q, Own = %q, Outside = %q", h.Dir(a), h.Own(a), h.Outside(a))
	}
	if got := h.Layer(a, "web"); got != "/d/workspaces/web/settings.adopted.json" {
		t.Errorf("Layer = %q", got)
	}
	for _, other := range []profile.Account{{Name: "acme", Agent: profile.AgentCodex}, {Name: "globex", Agent: profile.AgentClaude}, {Agent: profile.AgentClaude}} {
		if h.Adopts(other) || h.Dir(other) != h.Own(other) || h.Layer(other, "web") != SettingsFile(h.Dirs, "web") {
			t.Errorf("%+v is adopted", other)
		}
	}
	for dir, want := range map[string]string{"": "acme", "/d/accounts/claude/acme": "acme", "/d/accounts/claude/globex": "globex", "/home/you/.claude": ""} {
		if name, ok := h.Named(profile.AgentClaude, dir); name != want || ok != (want != "") {
			t.Errorf("Named(claude, %q) = %q, %v, want %q", dir, name, ok, want)
		}
	}
	if name, ok := h.Named(profile.AgentCodex, ""); ok {
		t.Errorf("Named(codex, unset) = %q", name)
	}
}
