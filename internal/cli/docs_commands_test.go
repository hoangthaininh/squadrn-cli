package cli

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// userDocs are the hand-written docs whose sqd commands must exist in this build.
var userDocs = []string{
	"README.md", "CONTRIBUTING.md", "SECURITY.md",
	"docs/getting-started.md", "docs/profile.md", "docs/troubleshooting.md",
}

// shFence is a fenced block of shell commands; docSpan a code span that starts with a command.
var (
	shFence = regexp.MustCompile("(?ms)^```sh\n(.*?)^```")
	docSpan = regexp.MustCompile("`((?:sqd|squadrn) [^`\n]*)`")
)

// docCommands are the sqd commands of a doc: every line of its sh blocks and every code span.
// A span that names a command without arguments is a mention, so its arguments are not
// counted.
func docCommands(doc string) (lines []string, mentions map[string]bool) {
	mentions = map[string]bool{}
	for _, m := range shFence.FindAllStringSubmatch(doc, -1) {
		for _, l := range strings.Split(m[1], "\n") {
			l = strings.TrimPrefix(strings.TrimSpace(l), "$ ")
			if strings.HasPrefix(l, "sqd ") || strings.HasPrefix(l, "squadrn ") {
				lines = append(lines, l)
			}
		}
	}
	for _, m := range docSpan.FindAllStringSubmatch(doc, -1) {
		lines = append(lines, m[1])
		mentions[m[1]] = true
	}
	return lines, mentions
}

// Every sqd command the docs show names a real command, with flags it accepts and a valid
// number of arguments; <placeholders> stand for one argument.
func TestDocs_CommandsExist(t *testing.T) {
	seen := 0
	for _, name := range userDocs {
		b, err := os.ReadFile(filepath.Join("..", "..", name))
		if err != nil {
			t.Fatal(err)
		}
		lines, mentions := docCommands(string(b))
		for _, line := range lines {
			mention := mentions[line]
			if i := strings.Index(line, " #"); i >= 0 {
				line = line[:i]
			}
			for _, sep := range []string{" && ", " > ", " | "} {
				line = strings.SplitN(line, sep, 2)[0]
			}
			args := strings.Fields(line)[1:]
			if i := indexOf(args, "--"); i >= 0 {
				args = args[:i]
			}
			if slicesHasEllipsis(args) {
				continue
			}
			seen++
			checkDocCommand(t, name, line, args, mention)
		}
	}
	if seen < 30 {
		t.Fatalf("found only %d commands in the docs; is the pattern broken?", seen)
	}
}

func checkDocCommand(t *testing.T, doc, line string, args []string, mention bool) {
	t.Helper()
	for i, a := range args {
		if strings.HasPrefix(a, "<") || strings.HasPrefix(a, "'") || strings.HasPrefix(a, "\"") {
			args[i] = "x"
		}
	}
	root := (&app{getenv: func(string) string { return "" }}).newRootCmd()
	cmd, rest, err := root.Find(args)
	if err != nil || (cmd == root && len(rest) > 0 && !strings.HasPrefix(rest[0], "-")) {
		t.Errorf("%s: %q names no command", doc, line)
		return
	}
	cmd.InitDefaultHelpFlag()
	if err := cmd.ParseFlags(rest); err != nil {
		t.Errorf("%s: %q: %v", doc, line, err)
		return
	}
	if help, _ := cmd.Flags().GetBool("help"); help || (mention && len(cmd.Flags().Args()) == 0) {
		return
	}
	if err := cmd.ValidateArgs(cmd.Flags().Args()); err != nil {
		t.Errorf("%s: %q: %v", doc, line, err)
	}
}

func indexOf(ss []string, s string) int {
	for i, v := range ss {
		if v == s {
			return i
		}
	}
	return -1
}

// slicesHasEllipsis skips prose such as "sqd <command> ..." that shows a shape, not a command.
func slicesHasEllipsis(args []string) bool {
	for _, a := range args {
		if a == "…" || a == "..." || a == "<command>" {
			return true
		}
	}
	return false
}
