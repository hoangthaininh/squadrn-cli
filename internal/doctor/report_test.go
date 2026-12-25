package doctor

import (
	"errors"
	"strings"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/workspace"
)

func reportDeps() Deps {
	p := &profile.Profile{
		Schema: 1,
		Accounts: map[string]profile.Account{
			"work":        {Name: "work", Agent: profile.AgentClaude, Identity: "jane@acme.example"},
			"acme-claude": {Name: "acme-claude", Agent: profile.AgentClaude},
			"acme-codex":  {Name: "acme-codex", Agent: profile.AgentCodex},
		},
		Workspaces: map[string]profile.Workspace{
			"acme": {Name: "acme", Dir: "/home/jane/clients/acme", Client: "Acme Corp", Pools: map[profile.Agent][]string{profile.AgentClaude: {"acme-claude", "work"}}, Pick: profile.PickLeastUsed},
		},
	}
	return Deps{Home: "/home/jane", Machine: &workspace.Machine{Profile: p}}
}

func TestReport_ReplacesEveryPrivateValue(t *testing.T) {
	d := reportDeps()
	checks := []Check{
		{Scope: "machine", Level: LevelOK, Area: "shim", Message: "claude resolves to /home/jane/.local/share/squadrn/shims"},
		{Scope: "workspace acme", Level: LevelOK, Area: "claude", Message: "account acme-claude, signed in as jane@acme.example on jane-mbp"},
		{Scope: "workspace acme", Level: LevelInfo, Area: "claude", Message: "workspace acme runs on an account of Globex LLC", Private: []string{"Globex LLC"}},
		{Scope: "workspace acme", Level: LevelWarn, Area: "claude", Message: "folder ~/clients/acme/api and ~/clients/other, network and work items, key sk-ant-api03-abcdefghijkl", Code: "auth.identity_mismatch",
			Problem: msg.New("auth.identity_mismatch", map[string]string{"account": "work", "expected": "jane@acme.example", "actual": "bob@globex.example", "workspace": "acme", "dir_arg": "~/clients/acme"})},
	}
	out := Report(checks, d, ReportInfo{Version: "0.2.0", GOOS: "linux", GOARCH: "amd64", Shell: "zsh", Terminal: "ghostty", Hostname: "jane-mbp", User: "jane"})
	for _, leak := range []string{"jane", "acme", "Acme Corp", "Globex", "globex", "sk-ant-", "/home/", "@"} {
		if strings.Contains(out, leak) {
			t.Errorf("the report holds %q:\n%s", leak, out)
		}
	}
	for _, want := range []string{
		"<workspace-1 folder>/api", "~/clients/other", "network and account-3 items", "<redacted>", "<email>", "<organization>",
		"| workspace workspace-1 | warn | claude | `auth.identity_mismatch` |", "account account-1, signed in as <email> on <host>",
		"- accounts: 2 Claude, 1 Codex", "- workspaces: 1 in all, 1 with a pool, 1 with pick = least-used",
		"### Problems", "- `auth.identity_mismatch` ",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the report misses %q:\n%s", want, out)
		}
	}
}

func TestReport_WithoutAProfileGivesTheCode(t *testing.T) {
	d := Deps{Home: "/home/jane", ProfileErr: msg.New("profile.not_found", map[string]string{"path": "/home/jane/x"})}
	out := Report(nil, d, ReportInfo{Version: "0.2.0"})
	if !strings.Contains(out, "- profile: not loaded: profile.not_found") || strings.Contains(out, "### Problems") {
		t.Errorf("report:\n%s", out)
	}
	d.ProfileErr = errors.New("plain")
	if out := Report(nil, d, ReportInfo{}); !strings.Contains(out, "not loaded: internal.unexpected") {
		t.Errorf("report:\n%s", out)
	}
}

func TestReport_EscapesTableCells(t *testing.T) {
	out := Report([]Check{{Scope: "machine", Level: LevelOK, Area: "git", Message: "a | b\nc"}}, Deps{}, ReportInfo{})
	if !strings.Contains(out, `| a \| b c |`) {
		t.Errorf("report:\n%s", out)
	}
}

func TestReplaceWord_KeepsLongerNames(t *testing.T) {
	tests := []struct {
		s, old, want string
		path         bool
	}{
		{"work, network, work-2, rework, work.", "work", "X, network, work-2, rework, X.", false},
		{"/a/acme /a/acme/b /a/acme-old /a/acmeX /x/a/acme", "/a/acme", "P P/b /a/acme-old /a/acmeX /x/a/acme", true},
	}
	for _, tt := range tests {
		repl := "X"
		if tt.path {
			repl = "P"
		}
		if got := replaceWord(tt.s, tt.old, repl, tt.path); got != tt.want {
			t.Errorf("replaceWord(%q, %q) = %q, want %q", tt.s, tt.old, got, tt.want)
		}
	}
}
