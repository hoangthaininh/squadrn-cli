package workspace

import (
	"errors"
	"path/filepath"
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
