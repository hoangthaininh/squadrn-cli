package compat

import (
	"strings"
	"testing"
)

func TestAgents_Parse(t *testing.T) {
	for _, name := range []string{"claude", "codex"} {
		a, ok := For(name)
		if !ok || !strings.HasPrefix(a.InstallURL, "https://") || len(a.NonSession) == 0 {
			t.Errorf("For(%q) = %+v, %v", name, a, ok)
		}
	}
	if _, ok := For("gemini"); ok {
		t.Error("For(gemini) found an agent squadrn does not support")
	}
}

// The background-session commands must be in the list, or a flag inserted before them
// turns them into a prompt that opens a paid session.
func TestAgents_ClaudeKeepsBackgroundCommandsBare(t *testing.T) {
	a, _ := For("claude")
	for _, c := range []string{"daemon", "attach", "logs", "stop", "kill", "rm", "respawn", "auth", "--version"} {
		if !a.IsNonSession(c) {
			t.Errorf("%q opens no session but is not listed", c)
		}
	}
	if a.IsNonSession("-p") || a.IsNonSession("fix the tests") {
		t.Error("a prompt or -p was treated as a command without a session")
	}
}

// Codex lists session commands in the Commands section of its help next to commands that
// open none, so they are listed apart and outrank the help cache (ADR 0016).
func TestAgents_CodexSessionCommands(t *testing.T) {
	a, _ := For("codex")
	for _, c := range []string{"exec", "review", "resume", "fork", "agents"} {
		if !a.IsSession(c) || a.IsNonSession(c) {
			t.Errorf("%q opens a session: IsSession = %v, IsNonSession = %v", c, a.IsSession(c), a.IsNonSession(c))
		}
	}
	for _, c := range []string{"app", "app-server", "remote-control", "sandbox", "debug", "apply", "queue",
		"archive", "unarchive", "delete", "migrate-rollouts", "migrate-nfs-db", "cloud", "exec-server", "help"} {
		if !a.IsNonSession(c) {
			t.Errorf("%q opens no session but is not listed", c)
		}
	}
}

func TestAgents_ClaudeLists(t *testing.T) {
	a, _ := For("claude")
	if !a.IsNonSession("accept-program") {
		t.Error("accept-program opens no session but is not listed")
	}
	if len(a.Session) != 0 {
		t.Errorf("Claude opens sessions with flags and prompts, not subcommands: %q", a.Session)
	}
}

func TestAgents_ListsDoNotOverlap(t *testing.T) {
	for _, name := range []string{"claude", "codex"} {
		a, _ := For(name)
		for _, c := range a.Session {
			if a.IsNonSession(c) {
				t.Errorf("%s: %q is in both lists", name, c)
			}
		}
	}
}
