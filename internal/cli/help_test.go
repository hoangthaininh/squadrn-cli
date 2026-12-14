package cli

import (
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// Every argument of a usage line is described under Arguments in its --help, in the same
// order (ADR 0042); --dir <path> and other flag values are the flags' own.
func TestHelp_DescribesEveryArgument(t *testing.T) {
	root := (&app{getenv: func(string) string { return "" }}).newRootCmd()
	root.InitDefaultHelpCmd()
	seen := map[string]bool{}
	var walk func(*cobra.Command)
	walk = func(c *cobra.Command) {
		if c.Hidden {
			return
		}
		for _, sub := range c.Commands() {
			walk(sub)
		}
		use, _, _ := strings.Cut(c.Use, " --")
		use = strings.ReplaceAll(use, "[flags]", "")
		want := argsInUse.FindAllString(use, -1)
		if strings.Contains(c.Use, "args...") {
			want = append(want, "args...")
		}
		var got []string
		for _, arg := range argumentHelp[commandPath(c)] {
			got = append(got, arg.name)
		}
		seen[commandPath(c)] = true
		if strings.Join(got, " ") != strings.Join(want, " ") {
			t.Errorf("%s: Arguments lists %q, its usage line has %q", c.CommandPath(), got, want)
		}
	}
	walk(root)
	for path := range argumentHelp {
		if !seen[path] {
			t.Errorf("argumentHelp names %q, which is no visible command", path)
		}
	}
}

// The docs link names the release's tag, so the page matches the binary; any other build
// links main.
func TestDocsURL_FollowsRelease(t *testing.T) {
	for version, ref := range map[string]string{"1.2.0": "v1.2.0", "0.1.0-rc.3": "v0.1.0-rc.3", "dev": "main",
		"0.1.0-rc.3.0.20261214024005-9520b2e6712f+dirty": "main"} {
		if got := docsURL(version); !strings.Contains(got, "/tree/"+ref+"/docs/reference") {
			t.Errorf("docsURL(%q) = %q, want the %s tree", version, got, ref)
		}
	}
}
