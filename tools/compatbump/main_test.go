package main

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/compat"
)

func TestBump(t *testing.T) {
	data, err := os.ReadFile("../../" + agentsTOML)
	if err != nil {
		t.Fatal(err)
	}
	claude, _ := compat.For("claude")
	codex, _ := compat.For("codex")
	hi, _ := compat.ParseVersion(claude.MaxVersion)
	next := hi
	next.Patch++
	newer := fmt.Sprintf("%d.%d.%d", next.Major, next.Minor, next.Patch)

	out, old, err := bump(data, "claude", newer)
	if err != nil || old != claude.MaxVersion {
		t.Fatalf("bump = %q, %v; want old %s", old, err, claude.MaxVersion)
	}
	if !strings.Contains(string(out), "max_version = \""+newer+"\"") ||
		!strings.Contains(string(out), "max_version = \""+codex.MaxVersion+"\"") ||
		strings.Count(string(out), "max_version") != strings.Count(string(data), "max_version") {
		t.Errorf("only the claude max_version should change:\n%s", out)
	}

	if _, old, err := bump(data, "claude", claude.MaxVersion); err != nil || old != "" {
		t.Errorf("same version: old %q, err %v; want no change", old, err)
	}
	for _, tt := range []struct{ agent, version, want string }{
		{"claude", claude.Ceiling, "ceiling"},
		{"claude", newer + "-beta.1", "pre-releases"},
		{"gemini", "1.0.0", "unknown agent"},
	} {
		if _, _, err := bump(data, tt.agent, tt.version); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("bump(%s, %s) err = %v, want %q", tt.agent, tt.version, err, tt.want)
		}
	}
}

func TestNote(t *testing.T) {
	base := "# Changelog\n\n## [Unreleased]\n\n## [0.2.0] - 2026-12-15\n\n- x\n"
	got, err := note(base, "Claude Code", "2.1.350")
	if err != nil {
		t.Fatal(err)
	}
	want := "# Changelog\n\n## [Unreleased]\n\n### Compatibility\n\n- Tested with Claude Code 2.1.350.\n\n## [0.2.0] - 2026-12-15\n\n- x\n"
	if got != want {
		t.Fatalf("note =\n%q\nwant\n%q", got, want)
	}
	got, _ = note(got, "Codex", "0.178.0")
	got, _ = note(got, "Claude Code", "2.1.351")
	for _, line := range []string{"- Tested with Claude Code 2.1.351.", "- Tested with Codex 0.178.0."} {
		if strings.Count(got, line) != 1 {
			t.Errorf("want %q once in\n%s", line, got)
		}
	}
	if strings.Contains(got, "2.1.350") || strings.Count(got, "### Compatibility") != 1 || !strings.Contains(got, "## [0.2.0] - 2026-12-15\n\n- x\n") {
		t.Errorf("note:\n%s", got)
	}
	// An [Unreleased] with other entries keeps them.
	got, _ = note("## [Unreleased]\n\n### Fixed\n\n- a bug\n\n## [0.2.0]\n", "Claude Code", "2.1.350")
	if !strings.Contains(got, "### Fixed\n\n- a bug\n\n### Compatibility\n\n- Tested with Claude Code 2.1.350.\n\n## [0.2.0]") {
		t.Errorf("note:\n%q", got)
	}
}
