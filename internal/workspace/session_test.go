package workspace

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

func TestCheckSession_INV10(t *testing.T) {
	home := t.TempDir()
	acme := mkdir(t, filepath.Join(home, "acme"))
	solo := mkdir(t, filepath.Join(home, "solo"))
	other := mkdir(t, filepath.Join(home, "other"))
	m := load(t, home, `
[workspace.acme]
dir = "~/acme"
claude = "acme-claude"
[workspace.home]
dir = "~/home"
claude = "home-claude"
[workspace.solo]
dir = "~/solo"
codex = "acme-codex"
`)
	accountDir := func(name string) string { return filepath.Join(home, "data", "accounts", "claude", name) }
	tests := []struct {
		name, dir   string
		env         map[string]string
		wantCurrent string // empty: allowed
	}{
		{"outside every workspace", other, map[string]string{"SQUADRN_WORKSPACE": "home"}, ""},
		{"same workspace", acme, map[string]string{"SQUADRN_WORKSPACE": "acme", "CLAUDE_CONFIG_DIR": accountDir("acme-claude")}, ""},
		{"workspace named by another account", acme, map[string]string{"SQUADRN_WORKSPACE": "acme", "CLAUDE_CONFIG_DIR": accountDir("home-claude")}, "home-claude"},
		{"workspace named on the default config dir", acme, map[string]string{"SQUADRN_WORKSPACE": "acme"}, msg.Text("field.default_config_dir", nil)},
		{"workspace named without claude", solo, map[string]string{"SQUADRN_WORKSPACE": "solo", "CLAUDE_CONFIG_DIR": accountDir("acme-claude")}, "acme-claude"},
		{"other workspace", acme, map[string]string{"SQUADRN_WORKSPACE": "home"}, "home"},
		{"workspace outranks the account", acme, map[string]string{"SQUADRN_WORKSPACE": "home", "CLAUDE_CONFIG_DIR": accountDir("acme-claude")}, "home"},
		{"owner account", acme, map[string]string{"CLAUDE_CONFIG_DIR": accountDir("acme-claude")}, ""},
		{"other account", acme, map[string]string{"CLAUDE_CONFIG_DIR": accountDir("home-claude")}, "home-claude"},
		{"foreign config dir", acme, map[string]string{"CLAUDE_CONFIG_DIR": "/some/where/"}, "/some/where"},
		{"default config dir", acme, nil, msg.Text("field.default_config_dir", nil)},
		{"workspace without claude", solo, map[string]string{"CLAUDE_CONFIG_DIR": accountDir("acme-claude")}, "acme-claude"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := m.CheckSession(tt.dir, func(k string) string { return tt.env[k] })
			if tt.wantCurrent == "" {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				return
			}
			var e *msg.Error
			if !errors.As(err, &e) || e.Code != "launch.wrong_workspace" {
				t.Fatalf("err = %v, want launch.wrong_workspace", err)
			}
			if e.Args["current"] != tt.wantCurrent || e.Args["dir"] != tt.dir {
				t.Fatalf("args = %v, want current %q", e.Args, tt.wantCurrent)
			}
		})
	}
}

// With an account that is the user's own ~/.claude, an unset CLAUDE_CONFIG_DIR is that account: the
// launcher lets its processes start in the folders of its workspaces, and the hook also wants the
// workspace named, since only a session with the workspace's settings has it (ADR 0079).
func TestCheckSession_AdoptedAccount(t *testing.T) {
	home := t.TempDir()
	acme := mkdir(t, filepath.Join(home, "acme"))
	other := mkdir(t, filepath.Join(home, "home"))
	m := load(t, home, `
[workspace.acme]
dir = "~/acme"
claude = "acme-claude"
[workspace.home]
dir = "~/home"
claude = "home-claude"
`).Adopt("acme-claude")
	tests := []struct {
		name, dir, workspace, configDir string
		session, prompt                 string // the codes wanted; empty: allowed
	}{
		{"its workspace, named", acme, "acme", "", "", ""},
		{"its workspace, not named", acme, "", "", "", "launch.no_settings"},
		{"another workspace", other, "", "", "launch.wrong_workspace", "launch.wrong_workspace"},
		{"another workspace, named", other, "home", "", "launch.wrong_workspace", "launch.wrong_workspace"},
		{"outside every workspace", home, "", "", "", ""},
		{"a session from before the adoption", acme, "", filepath.Join(home, "data", "accounts", "claude", "acme-claude"), "", ""},
		{"another account", other, "", filepath.Join(home, "data", "accounts", "claude", "home-claude"), "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			getenv := func(k string) string {
				return map[string]string{"SQUADRN_WORKSPACE": tt.workspace, "CLAUDE_CONFIG_DIR": tt.configDir}[k]
			}
			for want, err := range map[string]error{"launcher " + tt.session: m.CheckSession(tt.dir, getenv), "hook " + tt.prompt: m.CheckPrompt(tt.dir, getenv)} {
				who, code, _ := strings.Cut(want, " ")
				var e *msg.Error
				if errors.As(err, &e); (e == nil) != (code == "") || e != nil && e.Code != code {
					t.Errorf("%s: %v, want %q", who, err, code)
				}
			}
		})
	}
}

// A name in config.toml counts only for a Claude account of the profile with a subscription.
func TestMachine_Adopt(t *testing.T) {
	m := load(t, t.TempDir(), "")
	for name, want := range map[string]string{"": "", "acme-claude": "acme-claude", "acme-codex": "", "nobody": ""} {
		got := m.Adopt(name)
		stale := ""
		if want == "" {
			stale = name
		}
		if got.Adopted != want || got.StaleAdoption != stale {
			t.Errorf("Adopt(%q) = %q, stale %q", name, got.Adopted, got.StaleAdoption)
		}
	}
}
