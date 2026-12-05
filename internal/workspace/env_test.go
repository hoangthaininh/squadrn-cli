package workspace

import (
	"slices"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
)

func TestApply_SetsUnsetsAndPrepends(t *testing.T) {
	environ := []string{
		"HOME=/h", "ANTHROPIC_API_KEY=sk-x", "CLAUDE_CONFIG_DIR=/old",
		"CLAUDE_CODE_PLUGIN_DIRS=/mine::/ours", "ANTHROPIC_API_KEY=dup", "NOEQUALS",
	}
	got := Apply(environ, []agent.EnvVar{
		agent.Set("CLAUDE_CONFIG_DIR", "/new"),
		agent.Unset("ANTHROPIC_API_KEY"),
		{Name: "CLAUDE_CODE_PLUGIN_DIRS", Value: ptr("/ours"), List: true},
		agent.Unset("NOT_SET_BEFORE"),
	})
	want := []string{"HOME=/h", "NOEQUALS", "CLAUDE_CONFIG_DIR=/new", "CLAUDE_CODE_PLUGIN_DIRS=/ours:/mine"}
	if !slices.Equal(got, want) {
		t.Fatalf("Apply() =\n%q\nwant\n%q", got, want)
	}
}

func TestApply_ListWithoutAnEarlierValue(t *testing.T) {
	got := Apply(nil, []agent.EnvVar{{Name: "L", Value: ptr("/a"), List: true}})
	if !slices.Equal(got, []string{"L=/a"}) {
		t.Fatalf("Apply() = %q", got)
	}
}

func ptr(s string) *string { return &s }

// A core plugin folder of another squadrn version, left by an older eval "$(sqd env)" or a
// parent session, would load a second, stale copy of the plugin.
func TestApply_DropsStaleCoreFolders(t *testing.T) {
	environ := []string{"CLAUDE_CODE_PLUGIN_DIRS=/d/core/1.0.0/plugins:/mine:/d/core-other"}
	got := Apply(environ, []agent.EnvVar{
		{Name: "CLAUDE_CODE_PLUGIN_DIRS", Value: ptr("/d/core/1.0.1/plugins"), List: true, Stale: "/d/core"},
	})
	want := []string{"CLAUDE_CODE_PLUGIN_DIRS=/d/core/1.0.1/plugins:/mine:/d/core-other"}
	if !slices.Equal(got, want) {
		t.Fatalf("Apply() = %q, want %q", got, want)
	}
}
