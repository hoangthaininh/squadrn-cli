package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/compat"
)

// fakeAgents puts claude and codex on PATH, each printing a --help whose Commands section
// lists the given subcommands.
func fakeAgents(t *testing.T, commands map[string][]string) {
	t.Helper()
	dir := t.TempDir()
	for name, list := range commands {
		var b strings.Builder
		b.WriteString("#!/bin/sh\ncat <<'HELP'\nUsage: " + name + " [options] [command]\n\nOptions:\n  -h, --help  Show help\n\nCommands:\n")
		for _, c := range list {
			b.WriteString("  " + c + "     does something; a description\n               that wraps\n")
		}
		b.WriteString("\nHELP\n")
		//nolint:gosec // G306: a test program must be executable
		if err := os.WriteFile(filepath.Join(dir, name), []byte(b.String()), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+"/usr/bin:/bin")
}

// known is what agents.toml lists for an agent: session and non_session without flags.
func known(t *testing.T, name string) []string {
	t.Helper()
	a, _ := compat.For(name)
	var out []string
	for _, c := range append(append([]string{}, a.Session...), a.NonSession...) {
		if !strings.HasPrefix(c, "-") {
			out = append(out, c)
		}
	}
	return out
}

func runCommands(t *testing.T) (int, string) {
	t.Helper()
	var out bytes.Buffer
	code := run(context.Background(), []string{"-commands"}, &out, &out, nil)
	return code, out.String()
}

func TestCommands_MatchingAgentsTOML(t *testing.T) {
	claude := known(t, "claude")
	// Aliases are listed as "stop|kill" in the real help; both names count.
	fakeAgents(t, map[string][]string{"claude": append([]string{"stop|kill"}, claude...), "codex": known(t, "codex")})
	code, out := runCommands(t)
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	wantLines(t, out, "claude: ", "0 new, 0 not in help", "codex: ")
}

func TestCommands_NewAndGone(t *testing.T) {
	claude := known(t, "claude")
	fakeAgents(t, map[string][]string{
		"claude": append(claude[1:], "teleport"), // the first known one is gone
		"codex":  known(t, "codex"),
	})
	code, out := runCommands(t)
	if code != 1 {
		t.Fatalf("exit %d, want 1\n%s", code, out)
	}
	wantLines(t, out, "new command   claude teleport", "not in help   claude "+claude[0]+" (hidden or removed; check by hand)", "1 new, 1 not in help")

	// A command missing from the help alone does not fail: claude daemon is hidden.
	fakeAgents(t, map[string][]string{"claude": claude[1:], "codex": known(t, "codex")})
	code, out = runCommands(t)
	if code != 0 {
		t.Fatalf("exit %d, want 0\n%s", code, out)
	}
	wantLines(t, out, "not in help   claude "+claude[0])
}

func TestCommands_CouldNotCheck(t *testing.T) {
	fakeAgents(t, map[string][]string{"claude": known(t, "claude")}) // no codex
	code, out := runCommands(t)
	if code != exitUnchecked || !strings.Contains(out, "codex is not installed") {
		t.Errorf("exit %d\n%s", code, out)
	}
	fakeAgents(t, map[string][]string{"claude": nil, "codex": known(t, "codex")})
	code, out = runCommands(t)
	if code != exitUnchecked || !strings.Contains(out, "claude --help has no Commands section") {
		t.Errorf("exit %d\n%s", code, out)
	}
}

// A new subcommand of one agent still counts when the other cannot be checked.
func TestCommands_NewAndUnchecked(t *testing.T) {
	fakeAgents(t, map[string][]string{"claude": append(known(t, "claude"), "teleport")})
	code, out := runCommands(t)
	if code != exitChanged|exitUnchecked {
		t.Errorf("exit %d, want 3\n%s", code, out)
	}
}

func TestCommands_AgentNotInCompat(t *testing.T) {
	saved := watchedAgents
	watchedAgents = []string{"gemini"}
	t.Cleanup(func() { watchedAgents = saved })
	fakeAgents(t, map[string][]string{"gemini": {"run"}})
	code, out := runCommands(t)
	if code != exitUnchecked || !strings.Contains(out, "gemini is not in internal/compat/agents.toml") {
		t.Errorf("exit %d\n%s", code, out)
	}
}
