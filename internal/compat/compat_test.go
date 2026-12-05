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
