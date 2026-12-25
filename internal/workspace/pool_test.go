package workspace

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

const pool = `
[account.spare-claude]
agent = "claude"
plan  = "max"
auth  = "subscription"
[workspace.acme]
dir = "~/acme"
claude = ["acme-claude", "spare-claude"]
codex = "acme-codex"
`

// Account returns the picked account while the pool still lists it, else the default.
func TestAccount_SelectionFallsBackToDefault(t *testing.T) {
	m := load(t, t.TempDir(), pool)
	ws := m.Profile.Workspaces["acme"]
	tests := []struct {
		name      string
		selection state.Selection
		want      string
		wantValid bool
	}{
		{"no selection", nil, "acme-claude", false},
		{"picked in the pool", state.Selection{"acme": {"claude": "spare-claude"}}, "spare-claude", true},
		{"picked the default", state.Selection{"acme": {"claude": "acme-claude"}}, "acme-claude", true},
		{"no longer in the pool", state.Selection{"acme": {"claude": "home-claude"}}, "acme-claude", false},
		{"pick of another workspace", state.Selection{"home": {"claude": "spare-claude"}}, "acme-claude", false},
		{"pick of another agent", state.Selection{"acme": {"codex": "spare-claude"}}, "acme-claude", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m.Selection = tt.selection
			acct, ok := m.Account(ws, profile.AgentClaude)
			if !ok || acct.Name != tt.want {
				t.Errorf("Account = %q, %v; want %q", acct.Name, ok, tt.want)
			}
			if _, valid := m.Selected(ws, profile.AgentClaude); valid != tt.wantValid {
				t.Errorf("Selected valid = %v, want %v", valid, tt.wantValid)
			}
		})
	}
	m.Selection = state.Selection{"acme": {"claude": "spare-claude"}}
	if acct, _ := m.Account(profile.Workspace{Pools: map[profile.Agent][]string{profile.AgentClaude: {"acme-claude"}}}, profile.AgentClaude); acct.Name != "acme-claude" {
		t.Errorf("a workspace with no name took a pick: %s", acct.Name)
	}
	vars := m.Env(ws)
	found := false
	for _, v := range vars {
		if v.Name == "CLAUDE_CONFIG_DIR" && v.Value != nil {
			found = filepath.Base(*v.Value) == "spare-claude"
		}
	}
	if !found {
		t.Errorf("Env does not use the picked account: %v", vars)
	}
}

// Any account of the pool may work in the workspace, so a session started before a switch
// is not refused; an account outside the pool still is (INV-10, ADR 0039).
func TestCheckSession_AcceptsEveryPoolAccount(t *testing.T) {
	home := t.TempDir()
	acme := mkdir(t, filepath.Join(home, "acme"))
	m := load(t, home, pool)
	m.Selection = state.Selection{"acme": {"claude": "spare-claude"}}
	dir := func(name string) string { return filepath.Join(home, "data", "accounts", "claude", name) }
	for name, wantOK := range map[string]bool{"acme-claude": true, "spare-claude": true, "home-claude": false} {
		env := map[string]string{"SQUADRN_WORKSPACE": "acme", "CLAUDE_CONFIG_DIR": dir(name)}
		err := m.CheckSession(acme, func(k string) string { return env[k] })
		var e *msg.Error
		switch {
		case wantOK && err != nil:
			t.Errorf("%s refused: %v", name, err)
		case !wantOK && (!errors.As(err, &e) || e.Code != "launch.wrong_workspace"):
			t.Errorf("%s: err = %v, want launch.wrong_workspace", name, err)
		}
	}
}

// Load reads the selection next to the snapshot; a file that is not one stops it.
func TestLoad_ReadsSelection(t *testing.T) {
	home := t.TempDir()
	dirs := xdg.Dirs{Config: filepath.Join(home, "cfg"), State: filepath.Join(home, "state")}
	getenv := func(string) string { return "" }
	folder := filepath.Join(dirs.Config, "profile")
	writeFile(t, filepath.Join(folder, ProfileFile), accounts+pool)
	if err := state.WriteSnapshot(dirs.State, folder, state.Snapshot{Data: []byte(accounts + pool)}); err != nil {
		t.Fatal(err)
	}
	if err := state.WriteSelection(dirs.State, state.Selection{"acme": {"claude": "spare-claude"}}); err != nil {
		t.Fatal(err)
	}
	m, err := Load(dirs, home, getenv, "")
	if err != nil {
		t.Fatal(err)
	}
	if acct, _ := m.Account(m.Profile.Workspaces["acme"], profile.AgentClaude); acct.Name != "spare-claude" {
		t.Errorf("Account = %s, want spare-claude", acct.Name)
	}
	if err := os.WriteFile(state.SelectionPath(dirs.State), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	var e *msg.Error
	if _, err := Load(dirs, home, getenv, ""); !errors.As(err, &e) || e.Code != "state.invalid" {
		t.Errorf("broken selection: %v, want state.invalid", err)
	}
}
