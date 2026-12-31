package codex

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/agent/agenttest"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

var planDirs = xdg.Dirs{Data: "/home/you/.local/share/squadrn"}

func plan(t *testing.T, tiers bool, instructions []byte) map[string]state.Change {
	t.Helper()
	p := agenttest.Profile(t)
	if !tiers {
		p.Tiers.Codex = nil
	}
	c := New(agent.Homes{Dirs: planDirs}, p.Tiers.Codex, agent.Host{Home: agenttest.Home, Binary: agenttest.Binary, Instructions: instructions})
	got := map[string]state.Change{}
	home := agent.Homes{Dirs: planDirs}.Dir(p.Accounts["acme-codex"])
	for _, ch := range c.Plan(p.Accounts["acme-codex"], *p) {
		rel, err := filepath.Rel(home, ch.Path)
		if err != nil || strings.HasPrefix(rel, "..") {
			t.Fatalf("%s is outside CODEX_HOME", ch.Path)
		}
		if ch.Action != state.ActionCreate || ch.Mode != 0o600 || ch.Account != "acme-codex" || (ch.JSONKey != "") != (rel == "config.toml" || rel == HooksFile) {
			t.Errorf("%s: change = %+v", rel, ch)
		}
		if ch.Seed != nil {
			ch = state.Change{Path: ch.Path, Content: ch.Seed} // the file its keys make
		} else if _, dup := got[rel]; dup && rel != HooksFile { // one change for each hook
			t.Fatalf("%s is planned twice", rel)
		}
		got[rel] = ch
	}
	return got
}

// The three files are the spec's samples, "Mẫu cấu hình do sync sinh", byte for byte.
func TestPlan_MatchesTheSpecSamples(t *testing.T) {
	got := plan(t, true, nil)
	cases := map[string]string{
		"config.toml":          managed + "model           =",
		"review.config.toml":   managed + "# Used with: codex --profile review",
		"agents/explorer.toml": managed + `name        = "explorer"`,
	}
	for file, first := range cases {
		want := agenttest.Block(t, "toml", first)
		if string(got[file].Content) != want {
			t.Errorf("%s:\n%s\nwant (spec):\n%s", file, got[file].Content, want)
		}
	}
	if _, ok := got["AGENTS.md"]; ok {
		t.Error("AGENTS.md planned although the profile has none")
	}
	if len(got) != 4 { // with hooks.json
		t.Errorf("planned %d files, want 4", len(got))
	}
}

// Without [tier.codex], no model line is written, so Codex keeps its own default.
func TestPlan_WithoutTiersLeavesModelsOut(t *testing.T) {
	for file, ch := range plan(t, false, nil) {
		if strings.Contains(string(ch.Content), "model ") || strings.Contains(string(ch.Content), "default_subagent_model") {
			t.Errorf("%s names a model without tier.codex:\n%s", file, ch.Content)
		}
	}
	cfg := string(plan(t, false, nil)["config.toml"].Content)
	if !strings.Contains(cfg, `default_subagent_reasoning_effort = "medium"`) || !strings.Contains(cfg, `sandbox_mode    = "workspace-write"`) {
		t.Errorf("config.toml lost its other keys:\n%s", cfg)
	}
}

func TestPlan_CopiesTheProfileInstructions(t *testing.T) {
	text := []byte("# Team rules\n\nRun the tests before committing.\n")
	got := plan(t, true, text)["AGENTS.md"]
	if !reflect.DeepEqual(got.Content, text) {
		t.Errorf("AGENTS.md = %q, want the profile's", got.Content)
	}
}

func TestPlan_IsStable(t *testing.T) {
	if !reflect.DeepEqual(plan(t, true, nil), plan(t, true, nil)) {
		t.Error("two plans of the same profile differ")
	}
}

// Each key sync tracks is in the file it creates, with the same value, and none is missing.
func TestPlan_ConfigKeysAreTheFile(t *testing.T) {
	for _, tiers := range []bool{true, false} {
		p := agenttest.Profile(t)
		if !tiers {
			p.Tiers.Codex = nil
		}
		c := New(agent.Homes{Dirs: planDirs}, p.Tiers.Codex, agent.Host{Home: agenttest.Home, Binary: agenttest.Binary})
		var file map[string]any
		if err := toml.Unmarshal(c.config(), &file); err != nil {
			t.Fatal(err)
		}
		want := map[string]string{}
		for name, v := range file {
			table, ok := v.(map[string]any)
			if !ok {
				table = map[string]any{"": v}
			}
			for k, v := range table {
				b, _ := json.Marshal(v)
				want[strings.TrimSuffix(name+"."+k, ".")] = string(b)
			}
		}
		got := map[string]string{}
		for _, k := range c.configKeys() {
			got[k.name] = string(k.value)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("tiers %v: keys %v, the file has %v", tiers, got, want)
		}
	}
}
