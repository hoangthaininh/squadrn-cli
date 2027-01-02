package claude

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/agent/agenttest"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

var planDirs = xdg.Dirs{Data: "/home/you/.local/share/squadrn"}

func plan(t *testing.T, account string) []state.Change {
	t.Helper()
	p := agenttest.Profile(t)
	c := New(agent.Homes{Dirs: planDirs}, "1.0.0", agent.Host{Home: agenttest.Home, Binary: agenttest.Binary})
	return c.Plan(p.Accounts[account], *p)
}

func change(t *testing.T, changes []state.Change, path string) state.Change {
	t.Helper()
	for _, c := range changes {
		if c.Path == path && c.JSONKey == "" {
			return c
		}
	}
	t.Fatalf("no change for %s", path)
	return state.Change{}
}

// merge applies the JSONKey changes on path to an empty object, as sync will.
func merge(t *testing.T, changes []state.Change, path string) map[string]any {
	t.Helper()
	root := map[string]any{}
	for _, c := range changes {
		if c.Path != path {
			continue
		}
		if c.JSONKey == "" {
			t.Fatalf("%s is written whole; the account's settings.json is merged key by key", path)
		}
		var v any
		if err := json.Unmarshal(c.Content, &v); err != nil {
			t.Fatalf("%s: %v", c.JSONKey, err)
		}
		key, list := strings.CutSuffix(c.JSONKey, "[]")
		parts := strings.Split(key, ".")
		m := root
		for _, part := range parts[:len(parts)-1] {
			next, ok := m[part].(map[string]any)
			if !ok {
				next = map[string]any{}
				m[part] = next
			}
			m = next
		}
		last := parts[len(parts)-1]
		if list {
			old, _ := m[last].([]any)
			m[last] = append(old, v)
		} else {
			m[last] = v
		}
	}
	return root
}

// The account's settings.json keys are the spec's sample, "Khóa settings.json do sync quản lý".
func TestPlan_AccountSettingsMatchTheSpec(t *testing.T) {
	got := merge(t, plan(t, "acme-claude"), filepath.Join(planDirs.Data, "accounts/claude/acme-claude/settings.json"))
	var want map[string]any
	if err := json.Unmarshal([]byte(agenttest.Block(t, "json", "{\n  \"permissions\": {\n    \"deny\"")), &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		a, _ := json.MarshalIndent(got, "", "  ")
		b, _ := json.MarshalIndent(want, "", "  ")
		t.Errorf("settings.json keys:\n%s\nwant (spec):\n%s", a, b)
	}
}

func TestPlan_EveryJSONElementIsItsOwnChange(t *testing.T) {
	n := 0
	for _, c := range plan(t, "acme-claude") {
		if c.JSONKey == "permissions.deny[]" {
			n++
		}
		if c.JSONKey == "permissions.deny" {
			t.Fatal("permissions.deny is written as a whole list; each element must be its own change")
		}
	}
	if want := len(denyRules) + 2; n != want { // and the sign-in files
		t.Errorf("%d deny changes, want %d", n, want)
	}
}

func TestPlan_APIKeyAccountGetsAHelper(t *testing.T) {
	c := New(agent.Homes{Dirs: planDirs}, "1.0.0", agent.Host{Home: agenttest.Home, Binary: "/opt/my tools/squadrn"})
	a := profile.Account{Name: "ci", Agent: profile.AgentClaude, Plan: "api", Auth: profile.AuthAPIKey, Secret: "pass:anthropic/ci"} //nolint:gosec // a reference, not a secret
	p := profile.Profile{Tiers: profile.Tiers{Claude: map[string]map[profile.Tier]string{"api": {profile.TierFast: "haiku"}}}}
	got := merge(t, c.Plan(a, p), filepath.Join(planDirs.Data, "accounts/claude/ci/settings.json"))
	if got["apiKeyHelper"] != "'/opt/my tools/squadrn' internal secret-resolve ci" {
		t.Errorf("apiKeyHelper = %q", got["apiKeyHelper"])
	}
	// processWrapper is read as a list of arguments, not by a shell: a path with a space
	// is written as a JSON array inside the string (Corporate launcher).
	if got["processWrapper"] != `["/opt/my tools/squadrn","internal","launch"]` {
		t.Errorf("processWrapper = %q", got["processWrapper"])
	}
	if _, ok := merge(t, plan(t, "acme-claude"), filepath.Join(planDirs.Data, "accounts/claude/acme-claude/settings.json"))["apiKeyHelper"]; ok {
		t.Error("a subscription account got an apiKeyHelper")
	}
}

// The workspace layer is the spec's full sample for acme, byte for byte.
func TestPlan_WorkspaceLayerMatchesTheSpec(t *testing.T) {
	got := change(t, plan(t, "acme-claude"), agent.SettingsFile(planDirs, "acme"))
	want := agenttest.Block(t, "json", "{\n  \"$schema\": \"https://json.schemastore.org/claude-code-settings.json\",\n  \"model\": \"sonnet\",\n  \"effortLevel\"")
	if string(got.Content) != want {
		t.Errorf("workspace layer:\n%s\nwant (spec):\n%s", got.Content, want)
	}
	if got.Mode != 0o600 || got.Action != state.ActionCreate || got.Account != "acme-claude" {
		t.Errorf("change = %+v", got)
	}
}

// personal: a tier instead of a model, Code Mode, and cross-session messages accepted
// with ListAgents allowed again.
func TestPlan_WorkspaceLayerOptionalKeys(t *testing.T) {
	changes := plan(t, "personal-claude")
	var got map[string]any
	if err := json.Unmarshal(change(t, changes, agent.SettingsFile(planDirs, "personal")).Content, &got); err != nil {
		t.Fatal(err)
	}
	if got["model"] != "sonnet" || got["crossSessionInbound"] != "accept" {
		t.Errorf("model = %v, crossSessionInbound = %v", got["model"], got["crossSessionInbound"])
	}
	// The workspace stays named next to it: a background session has no other source for it.
	if env, _ := got["env"].(map[string]any); env["CLAUDE_CODE_EXPERIMENTAL_CODE_MODE"] != "1" || env["SQUADRN_WORKSPACE"] != "personal" {
		t.Errorf("env = %v", got["env"])
	}
	deny := got["permissions"].(map[string]any)["deny"].([]any)
	for _, r := range deny {
		if r == "ListAgents" {
			t.Error("ListAgents is denied in a workspace with cross_session")
		}
	}
	// Claude is told how to find the sessions of other accounts, and may look (ADR 0082).
	content := string(change(t, changes, agent.SettingsFile(planDirs, "personal")).Content)
	for _, want := range []string{`"SessionStart"`, `internal hook note-peers"`, `"Bash(sqd ps --peers)"`} {
		if !strings.Contains(content, want) {
			t.Errorf("personal has no %s:\n%s", want, content)
		}
	}
	if other := string(change(t, changes, agent.SettingsFile(planDirs, "globex")).Content); strings.Contains(other, "peers") {
		t.Errorf("globex, without cross_session, mentions peers:\n%s", other)
	}
	// globex sets nothing: no model key, and ListAgents stays denied.
	var globex map[string]any
	if err := json.Unmarshal(change(t, changes, agent.SettingsFile(planDirs, "globex")).Content, &globex); err != nil {
		t.Fatal(err)
	}
	if _, ok := globex["model"]; ok {
		t.Error("globex got a model key without agent.model or agent.tier")
	}
	if !strings.Contains(string(change(t, changes, agent.SettingsFile(planDirs, "globex")).Content), `"ListAgents"`) {
		t.Error("globex does not deny ListAgents")
	}
	for _, c := range changes {
		if c.Path == agent.SettingsFile(planDirs, "acme") {
			t.Error("personal-claude planned acme's workspace layer, which belongs to acme-claude")
		}
	}
}

// Explore is generated per plan from the fast tier, read-only like the built-in.
func TestPlan_ExploreMatchesTheSpec(t *testing.T) {
	got := change(t, plan(t, "acme-claude"), filepath.Join(planDirs.Data, "accounts/claude/acme-claude/agents/Explore.md"))
	want := agenttest.Block(t, "markdown", "---\nname: Explore\n")
	if string(got.Content) != want {
		t.Errorf("Explore.md:\n%s\nwant (spec):\n%s", got.Content, want)
	}
}

func TestPlan_IDELink(t *testing.T) {
	var found bool
	for _, c := range plan(t, "acme-claude") {
		if c.Path == filepath.Join(planDirs.Data, "accounts/claude/acme-claude/ide") {
			found = c.Symlink == "/home/you/.claude/ide" && len(c.Content) == 0
		}
	}
	if !found {
		t.Error("no ide link to ~/.claude/ide")
	}
}

// Every key written is in compat's list, which docscheck follows (spec "Việc cần xác minh").
func TestPlan_KeysAreKnownToCompat(t *testing.T) {
	for _, c := range plan(t, "personal-claude") {
		if c.JSONKey != "" {
			top, _, _ := strings.Cut(strings.TrimSuffix(c.JSONKey, "[]"), ".")
			if !knownKey(top) {
				t.Errorf("%s is not in compat's settings_keys", c.JSONKey)
			}
		}
		if strings.HasSuffix(c.Path, "settings.json") && c.JSONKey == "" {
			var m map[string]any
			if err := json.Unmarshal(c.Content, &m); err != nil {
				t.Fatal(err)
			}
			for k := range m {
				if !knownKey(k) {
					t.Errorf("%s: %s is not in compat's settings_keys", c.Path, k)
				}
			}
		}
	}
}

// Plan is deterministic, so sync shows the same plan twice.
func TestPlan_IsStable(t *testing.T) {
	if !reflect.DeepEqual(plan(t, "personal-claude"), plan(t, "personal-claude")) {
		t.Error("two plans of the same profile differ")
	}
}
