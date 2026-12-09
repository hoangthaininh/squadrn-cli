package main

import (
	"os/exec"
	"strings"
	"testing"
)

const oldTOML = `
[[index]]
url = "https://code.claude.com/docs/llms.txt"

[[dep]]
id = "claude.a"
url = "https://code.claude.com/docs/en/a.md"
section = "A"
verified = "2026-12-01"
hash = "sha256:1"
used_by = ["sync"]

[[dep]]
id = "claude.b"
url = "https://code.claude.com/docs/en/b.md"
section = "B"
verified = "2026-12-01"
hash = "sha256:2"

[[dep]]
id = "claude.gone"
url = "https://code.claude.com/docs/en/g.md"
section = "G"
verified = "2026-12-01"
hash = "sha256:3"
`

const newTOML = `
[[dep]]
id = "claude.a"
url = "https://code.claude.com/docs/en/a.md"
section = "A"
verified = "2026-12-01"
hash = "sha256:1"

[[dep]]
id = "claude.b"
url = "https://code.claude.com/docs/en/b.md"
section = "B"
verified = "2026-12-20"
hash = "sha256:9"

[[dep]]
id = "codex.new"
url = "https://learn.chatgpt.com/docs/n.md"
section = "N"
verified = "2026-12-20"
hash = "sha256:4"
`

func TestDiffDeps(t *testing.T) {
	old, err := parseDeps([]byte(oldTOML))
	if err != nil {
		t.Fatal(err)
	}
	now, err := parseDeps([]byte(newTOML))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range diffDeps(old, now) {
		got = append(got, c.kind+" "+c.dep.ID)
	}
	want := "changed claude.b, removed claude.gone, added codex.new"
	if strings.Join(got, ", ") != want {
		t.Fatalf("diffDeps = %v, want %s", got, want)
	}
	if none, _ := parseDeps(nil); len(none) != 0 {
		t.Fatal("no docs.toml has entries")
	}
}

var agents = []agentRange{{"Claude Code", "2.1.293", "2.1.337", "2.2.0"}, {"Codex", "0.171.0", "0.174.0", "0.179.0"}}

func TestRender_Release(t *testing.T) {
	old, _ := parseDeps([]byte(oldTOML))
	now, _ := parseDeps([]byte(newTOML))
	got := notes{tag: "v0.2.0", prev: "v0.1.0", agents: agents, deps: len(now), changes: diffDeps(old, now)}.render()
	want := "## Tested agent versions\n\n" +
		"- Claude Code 2.1.293 to 2.1.337, accepted below 2.2.0\n- Codex 0.171.0 to 0.174.0, accepted below 0.179.0\n\n" +
		"A newer version below the ceiling works without a warning. With an older version, or at the\n" +
		"ceiling and past it, `sqd sync` stops until you pass `--force`, and `sqd doctor` warns.\n\n" +
		"## Tracked docs\n\n" +
		"squadrn relies on 3 sections of the Claude Code, Claude API and Codex docs, listed in\n" +
		"`tools/docscheck/docs.toml`. Changed since v0.1.0:\n\n" +
		"- changed `claude.b`: [B](https://code.claude.com/docs/en/b.md), verified 2026-12-20\n" +
		"- removed `claude.gone`: [G](https://code.claude.com/docs/en/g.md)\n" +
		"- added `codex.new`: [N](https://learn.chatgpt.com/docs/n.md), verified 2026-12-20"
	if got != want {
		t.Fatalf("render:\n%s\nwant:\n%s", got, want)
	}
}

func TestRender_FirstPreRelease(t *testing.T) {
	got := notes{tag: "v0.1.0-rc.1", agents: agents, deps: 55}.render()
	for _, want := range []string{
		"> **Pre-release for testing.** The install script and Homebrew install only stable\n> releases;",
		"releases/download/v0.1.0-rc.1/install.sh | SQUADRN_VERSION=0.1.0-rc.1 sh",
		"relies on 55 sections",
		"This is the first release.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("render lacks %q:\n%s", want, got)
		}
	}
	// GoReleaser adds the blank line before "## Changelog"; one more would show.
	if !strings.HasSuffix(got, "This is the first release.") {
		t.Errorf("render ends with a newline or lacks the docs line:\n%q", got)
	}
}

func TestRender_NothingChanged(t *testing.T) {
	got := notes{tag: "v0.1.1", prev: "v0.1.0", agents: agents, deps: 55}.render()
	if !strings.Contains(got, "None changed since v0.1.0.") || strings.Contains(got, "Pre-release") {
		t.Fatalf("render:\n%s", got)
	}
}

// TestBinaryLeavesReleasenotesOut: the release binary does not contain this tool, and nothing
// under internal/ imports it.
func TestBinaryLeavesReleasenotesOut(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go list")
	}
	out, err := exec.Command("go", "list", "-deps", "../../cmd/squadrn", "../../internal/...").CombinedOutput()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, out)
	}
	if strings.Contains(string(out), "tools/releasenotes") {
		t.Errorf("releasenotes is a dependency of the binary or of internal/:\n%s", out)
	}
	if !strings.Contains(string(out), "squadrn-cli/internal/cli") {
		t.Errorf("go list did not list the binary's packages:\n%s", out)
	}
}
