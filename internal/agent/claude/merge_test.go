package claude

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
)

const sampleLayer = `{
  "$schema": "https://x", "model": "sonnet", "env": {"SQUADRN_WORKSPACE": "acme"},
  "permissions": {"allow": ["Bash(go test *)"], "deny": ["Read(.env*)"], "disableBypassPermissionsMode": "disable"},
  "sandbox": {"enabled": true, "network": {"allowedDomains": ["proxy.golang.org"]}},
  "claudeMdExcludes": ["/home/you/.claude/CLAUDE.md"],
  "hooks": {"SessionStart": [{"hooks": [{"type": "command", "command": "ours"}]}]}
}`

// The user's value wins and lists are joined, but a rule of the workspace never gives way.
func TestMergeSettings(t *testing.T) {
	for _, tt := range []struct {
		name, user string
		want       map[string]any // what differs from the layer, by top-level key
		kept       []string
	}{
		{"nothing", `{}`, nil, nil},
		{"another model, a key of its own", `{"model": "opus", "verbose": true, "$schema": "y"}`, map[string]any{"model": "opus", "verbose": true}, nil},
		{"lists are joined, each entry once", `{"permissions": {"allow": ["Bash(go test *)", "Bash(ls)"], "deny": ["Read(x)"]}}`, map[string]any{
			"permissions": map[string]any{"allow": []any{"Bash(go test *)", "Bash(ls)"}, "deny": []any{"Read(.env*)", "Read(x)"}, "disableBypassPermissionsMode": "disable"},
		}, nil},
		{"hooks of both run", `{"hooks": {"SessionStart": [{"hooks": []}], "Stop": []}}`, map[string]any{"hooks": map[string]any{
			"SessionStart": []any{map[string]any{"hooks": []any{map[string]any{"type": "command", "command": "ours"}}}, map[string]any{"hooks": []any{}}}, "Stop": []any{},
		}}, nil},
		{"the sandbox stays on, its lists grow", `{"sandbox": {"enabled": false, "excludedCommands": ["docker *"], "network": {"allowedDomains": ["x.dev"]}}}`, map[string]any{
			"sandbox": map[string]any{"enabled": true, "excludedCommands": []any{"docker *"}, "network": map[string]any{"allowedDomains": []any{"proxy.golang.org", "x.dev"}}},
		}, []string{"sandbox.enabled"}},
		{"bypass stays off", `{"permissions": {"disableBypassPermissionsMode": "enable"}}`, nil, []string{"permissions.disableBypassPermissionsMode"}},
		{"nor a list of them", `{"permissions": {"deny": "x"}}`, nil, []string{"permissions.deny"}},
		{"another kind of value takes no rule away", `{"permissions": [], "sandbox": false, "claudeMdExcludes": "x", "hooks": null}`, nil,
			[]string{"claudeMdExcludes", "hooks", "permissions", "sandbox"}},
		{"what only squadrn sets", `{"disableAllHooks": true, "processWrapper": "x", "crossSessionInbound": "accept", "isolatePeerMachines": false, "disableDeepLinkRegistration": "x"}`, nil,
			[]string{"crossSessionInbound", "disableAllHooks", "disableDeepLinkRegistration", "isolatePeerMachines", "processWrapper"}},
		{"the same value is no conflict", `{"disableAllHooks": false, "crossSessionInbound": "refuse", "sandbox": {"enabled": true}}`, nil, nil},
		{"squadrn's own variables", `{"env": {"SQUADRN_WORKSPACE": "x", "CLAUDE_CODE_PLUGIN_DIRS": "/x"}}`, nil, []string{"env.CLAUDE_CODE_PLUGIN_DIRS", "env.SQUADRN_WORKSPACE"}},
		{"a byte order mark", "\xef\xbb\xbf" + `{"model": "opus"}`, map[string]any{"model": "opus"}, nil},
	} {
		got, err := MergeSettings([]byte(sampleLayer), []byte(tt.user), nil)
		if err != nil || got.Identity != "" {
			t.Errorf("%s: %q, %v", tt.name, got.Identity, err)
			continue
		}
		var want, have map[string]any
		if err := json.Unmarshal([]byte(sampleLayer), &want); err != nil {
			t.Fatal(err)
		}
		for k, v := range tt.want {
			want[k] = v
		}
		if err := json.Unmarshal(got.Settings, &have); err != nil || !reflect.DeepEqual(have, want) {
			t.Errorf("%s: %v\n got %v\nwant %v", tt.name, err, have, want)
		}
		if !slices.Equal(got.Kept, tt.kept) {
			t.Errorf("%s: kept %q, want %q", tt.name, got.Kept, tt.kept)
		}
	}
}

// A workspace that lets its sessions message each other keeps that too.
func TestMergeSettings_LayerDecidesMessages(t *testing.T) {
	got, err := MergeSettings([]byte(`{"crossSessionInbound": "accept"}`), []byte(`{"crossSessionInbound": "refuse"}`), nil)
	if err != nil || !slices.Equal(got.Kept, []string{"crossSessionInbound"}) || !strings.Contains(string(got.Settings), `"accept"`) {
		t.Errorf("%+v %s, %v", got, got.Settings, err)
	}
}

// INV-6: the env of the user's settings may hold a secret, so it is never in what is written.
func TestMergeSettings_INV6_EnvIsNotInTheFile(t *testing.T) {
	got, err := MergeSettings([]byte(sampleLayer), []byte(`{"env": {"MY_TOKEN": "s3cret", "N": 20000000000000001, "B": true, "GONE": null}}`), nil)
	if err != nil || strings.Contains(string(got.Settings), "s3cret") || strings.Contains(string(got.Settings), "MY_TOKEN") {
		t.Errorf("%s, %v", got.Settings, err)
	}
	if env := agent.Apply(nil, got.Env); !slices.Equal(env, []string{"B=true", "MY_TOKEN=s3cret", "N=20000000000000001"}) {
		t.Errorf("env = %q", env)
	}
}

// INV-1: settings that name who the session signs in as, or where its token goes, are refused.
func TestMergeSettings_INV1_IdentityIsTheAccounts(t *testing.T) {
	c := New(agent.Homes{}, "1.0.0", agent.Host{})
	vars := c.Env(profile.Account{Name: "a", Agent: profile.AgentClaude, Auth: profile.AuthSubscription}, profile.Workspace{})
	for _, tt := range []struct{ user, want string }{
		{`{"apiKeyHelper": "echo k"}`, "apiKeyHelper"},
		{`{"env": {"A": "b", "ANTHROPIC_API_KEY": "k"}}`, "env.ANTHROPIC_API_KEY"},
		{`{"env": {"ANTHROPIC_BASE_URL": "https://x"}}`, "env.ANTHROPIC_BASE_URL"},
		{`{"env": {"CLAUDE_CONFIG_DIR": "/x"}}`, "env.CLAUDE_CONFIG_DIR"},
		{`{"env": {"CLAUDE_CODE_USE_MANTLE": "1"}}`, "env.CLAUDE_CODE_USE_MANTLE"},
		{`{"env": {"HTTPS_PROXY": "http://p"}}`, ""},
	} {
		if got, err := MergeSettings([]byte(sampleLayer), []byte(tt.user), vars); err != nil || got.Identity != tt.want {
			t.Errorf("%s: identity %q, %v; want %q", tt.user, got.Identity, err, tt.want)
		}
	}
}

func TestMergeSettings_NotOneObject(t *testing.T) {
	for _, user := range []string{"", "null", "[]", `"x"`, `{"a": 1,}`, `{} {}`, "// c\n{}", "{bad"} {
		if got, err := MergeSettings([]byte(sampleLayer), []byte(user), nil); err == nil {
			t.Errorf("%q: %s", user, got.Settings)
		}
	}
}

// What an account that signs in to claude.ai does not take from the shell, and one with a key of
// its own, which may go through a gateway, does.
func TestEnv_LeavesNoOtherProvider(t *testing.T) {
	c := New(agent.Homes{}, "1.0.0", agent.Host{})
	shell := []string{"CLAUDE_CODE_USE_ANTHROPIC_AWS=1", "CLAUDE_CODE_USE_MANTLE=1", "CLAUDE_CODE_USE_ANTHROPIC_GOOGLE_CLOUD=1", "CLAUDE_CODE_OAUTH_REFRESH_TOKEN=x",
		"CLAUDE_CODE_OAUTH_SCOPES=x", "CLAUDE_CODE_PROCESS_WRAPPER=x", "ANTHROPIC_BASE_URL=x", "ANTHROPIC_CUSTOM_HEADERS=x", "HTTPS_PROXY=p"}
	gateway := []string{"ANTHROPIC_BASE_URL=x", "ANTHROPIC_CUSTOM_HEADERS=x"}
	for auth, want := range map[profile.Auth][]string{
		profile.AuthSubscription: nil, profile.AuthOAuthToken: nil, profile.AuthAPIKey: gateway, profile.AuthWIF: gateway,
	} {
		env := agent.Apply(shell, c.Env(profile.Account{Name: "a", Agent: profile.AgentClaude, Auth: auth}, profile.Workspace{}))
		env = slices.DeleteFunc(env, func(kv string) bool {
			return strings.HasPrefix(kv, "CLAUDE_CONFIG_DIR=") || strings.HasPrefix(kv, "ANTHROPIC_CONFIG_DIR=") || strings.HasPrefix(kv, pluginDirsVar+"=")
		})
		if want = append(slices.Clone(want), "HTTPS_PROXY=p"); !slices.Equal(env, want) {
			t.Errorf("%s: %q, want %q", auth, env, want)
		}
	}
}
