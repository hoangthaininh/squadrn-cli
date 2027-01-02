package profile

import (
	"slices"
	"testing"
)

const grantsBase = `schema = 1
[account.one]
agent = "claude"
auth  = "subscription"
[account.two]
agent = "claude"
auth  = "subscription"
[account.cx]
agent = "codex"
auth  = "subscription"
`

func grantTexts(t *testing.T, old, next string) []string {
	t.Helper()
	parse := func(text string) *Profile {
		if text == "" {
			return nil
		}
		p, err := Parse([]byte(grantsBase+text), "/home/you", nil)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	var out []string
	for _, g := range Grants(parse(old), parse(next)) {
		out = append(out, g.Workspace+" "+g.Text())
	}
	return out
}

// What an approval names: everything a profile lets agents do that the last one did not, and no
// more (ADR 0089).
func TestGrants(t *testing.T) {
	const plain = "[workspace.acme]\ndir = \"~/acme\"\nclaude = \"one\"\ncodex = \"cx\"\n"
	const all = plain + `[workspace.acme.gate]
command = "pnpm typecheck"
[workspace.acme.agent]
allow   = ["Bash(pnpm db:status *)"]
domains = ["github.com"]
trust_repos = true
cross_session = true
code_mode = true
safety = "basic"
`
	everything := []string{
		`acme runs "pnpm typecheck" when an agent stops, outside the sandbox`, "acme allows Bash(pnpm db:status *) without asking",
		"acme reaches github.com from the sandbox", "acme trusts its repositories: claude -p runs the hooks and MCP servers they bring",
		"acme lets its sessions message your other sessions", "acme turns on Code Mode, which runs JavaScript outside the sandbox",
		"acme goes from full to basic safety",
	}
	system := goos
	t.Cleanup(func() { goos = system })
	goos = "linux"
	for _, tt := range []struct {
		name, old, next string
		want            []string
	}{
		{"a plain workspace", "", plain, nil},
		{"all of it, in a new profile", "", all, everything},
		{"all of it, in a workspace that was plain", plain, all, everything},
		{"nothing new", all, all, nil},
		{"less than before", all, plain, nil},
		{"another gate", plain + "[workspace.acme.gate]\ncommand = \"make\"\n", plain + "[workspace.acme.gate]\ncommand = \"sh x\"\n", []string{`acme runs "sh x" when an agent stops, in a sandbox`}},
		{"the gate leaves its sandbox", plain + "[workspace.acme.gate]\ncommand = \"make\"\n", plain + "[workspace.acme.gate]\ncommand = \"make\"\nsandbox = false\n", []string{`acme runs "make" when an agent stops, outside the sandbox`}},
		{"and goes back", plain + "[workspace.acme.gate]\ncommand = \"make\"\nsandbox = false\n", plain + "[workspace.acme.gate]\ncommand = \"make\"\n", nil},
		{"one more rule", plain + "[workspace.acme.agent]\nallow = [\"Bash(a *)\"]\n", plain + "[workspace.acme.agent]\nallow = [\"Bash(b *)\", \"Bash(a *)\"]\n", []string{"acme allows Bash(b *) without asking"}},
		{"still less safety", plain + "[workspace.acme.agent]\nsafety = \"basic\"\n", plain + "[workspace.acme.agent]\nsafety = \"off\"\n", []string{"acme goes from basic to off safety"}},
		{"another account", plain, "[workspace.acme]\ndir = \"~/acme\"\nclaude = [\"two\", \"one\"]\ncodex = \"cx\"\n", []string{"acme runs claude on two instead of one"}},
		{"one more in the pool", plain, "[workspace.acme]\ndir = \"~/acme\"\nclaude = [\"one\", \"two\"]\ncodex = \"cx\"\n", nil},
		{"an agent less", plain, "[workspace.acme]\ndir = \"~/acme\"\nclaude = \"one\"\n", nil},
		{"a second workspace, in the order of names", plain, plain + "[workspace.aaa]\ndir = \"~/aaa\"\nclaude = \"two\"\n[workspace.aaa.agent]\nsafety = \"off\"\n", []string{"aaa goes from full to off safety"}},
	} {
		if got := grantTexts(t, tt.old, tt.next); !slices.Equal(got, tt.want) {
			t.Errorf("%s:\n got %q\nwant %q", tt.name, got, tt.want)
		}
	}
	goos = "darwin" // no sandbox for gates there
	if got := grantTexts(t, plain, plain+"[workspace.acme.gate]\ncommand = \"make\"\n"); !slices.Equal(got, []string{`acme runs "make" when an agent stops, outside the sandbox`}) {
		t.Errorf("macOS: %q", got)
	}
}
