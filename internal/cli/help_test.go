package cli

import (
	"encoding/json"
	"slices"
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

// The flag contract of ADR 0042: every command with a result has --json; every command that
// asks before it writes (it has --yes) also has --dry-run and -q; a check that exits 3 has
// -q. A new command that breaks it fails here. account logout hands the terminal to the agent,
// which has no dry run; its question is only for the user's own ~/.claude (ADR 0079).
func TestFlags_Contract(t *testing.T) {
	// Commands without --json, each for a reason: a script for the shell, or the agent's
	// own terminal session, which squadrn does not read.
	noJSON := map[string]bool{"completion": true, "run": true, "start": true, "account login": true, "account logout": true, "help": true}
	checks := map[string]bool{"doctor": true, "secret check": true}
	root := (&app{getenv: func(string) string { return "" }}).newRootCmd()
	root.InitDefaultHelpCmd()
	var walk func(*cobra.Command)
	walk = func(c *cobra.Command) {
		if c.Hidden {
			return
		}
		for _, sub := range c.Commands() {
			walk(sub)
		}
		if !c.Runnable() || c.HasAvailableSubCommands() || !c.HasParent() {
			return
		}
		path := commandPath(c)
		has := func(name string) bool { return c.Flags().Lookup(name) != nil }
		if !noJSON[path] && !has("json") {
			t.Errorf("%s: no --json", path)
		}
		if has("yes") && path != "account logout" && (!has("dry-run") || !has("quiet")) {
			t.Errorf("%s: asks before it writes but lacks --dry-run or -q", path)
		}
		if checks[path] && !has("quiet") {
			t.Errorf("%s: a check without -q", path)
		}
	}
	walk(root)
}

// sqd help --json gives every command --help lists, with its own flags, and one command's
// subtree when named (ADR 0049).
func TestHelpJSON_DescribesTheTree(t *testing.T) {
	out := runJSONHelp(t, "help", "--json")
	var env struct {
		Data struct {
			Command commandJSON `json:"command"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	root := env.Data.Command
	var names []string
	var use *commandJSON
	for i, c := range root.Commands {
		names = append(names, c.Path)
		if c.Path == "use" {
			use = &root.Commands[i]
		}
		if strings.HasPrefix(c.Path, "internal") || c.Path == "__complete" {
			t.Errorf("a hidden command is listed: %s", c.Path)
		}
	}
	if use == nil {
		t.Fatalf("no use command in %v", names)
	}
	var flags []string
	for _, f := range use.Flags {
		flags = append(flags, f.Name)
		if strings.Contains(f.Usage, "`") {
			t.Errorf("usage of --%s keeps backquotes: %q", f.Name, f.Usage)
		}
	}
	if !slices.Contains(flags, "pick") || slices.Contains(flags, "help") || slices.Contains(flags, "color") {
		t.Errorf("use flags = %v", flags)
	}
	if use.Usage != "sqd use [account] [flags]" || use.Group == "" || len(use.Examples) == 0 {
		t.Errorf("use = %+v", *use)
	}
}

func runJSONHelp(t *testing.T, args ...string) string {
	t.Helper()
	stdout, stderr := tempFile(t, "stdout"), tempFile(t, "stderr")
	a := &app{stdout: stdout, stderr: stderr, getenv: func(string) string { return "" }, color: "never"}
	cmd := a.newRootCmd()
	cmd.SetArgs(args)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("%v\n%s", err, readFile(t, stderr))
	}
	return readFile(t, stdout)
}
