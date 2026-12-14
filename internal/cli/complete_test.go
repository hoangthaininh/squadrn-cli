package cli

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// argsInUse finds an argument in a usage line, such as <name> or [account], other than
// [flags] and what follows "--".
var argsInUse = regexp.MustCompile(`<[^>]+>|\[[a-z]+\]`)

// Every argument and every flag that takes a value completes something, or says it takes
// free text, so the shell never falls back to file names by mistake (ADR 0041). A new
// command or flag without one fails here.
func TestCompletion_EveryArgumentAndValueFlag(t *testing.T) {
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
		use, _, _ := strings.Cut(c.Use, " -- ")
		use = strings.ReplaceAll(use, "[flags]", "")
		if c.Runnable() && argsInUse.MatchString(use) && c.ValidArgsFunction == nil && len(c.ValidArgs) == 0 {
			t.Errorf("%s: its arguments have no completion", c.CommandPath())
		}
		flags := c.LocalNonPersistentFlags()
		if c == root {
			flags = c.PersistentFlags()
		}
		flags.VisitAll(func(f *pflag.Flag) {
			if f.Hidden || f.Name == "help" || f.NoOptDefVal != "" || f.Value.Type() == "bool" {
				return
			}
			if _, ok := c.GetFlagCompletionFunc(f.Name); !ok {
				t.Errorf("%s --%s: its value has no completion", c.CommandPath(), f.Name)
			}
		})
	}
	walk(root)
}

// The script of each shell also completes squadrn, the binary sqd links to.
func TestCompletion_ScriptCoversBothNames(t *testing.T) {
	want := map[string]string{
		"bash": " -F __start_sqd sqd squadrn\n",
		"zsh":  "compdef _sqd sqd squadrn\n",
		"fish": "complete -c squadrn --wraps sqd\n",
	}
	for shell, line := range want {
		stdout := tempFile(t, "stdout")
		a := &app{stdout: stdout, stderr: tempFile(t, "stderr"), getenv: noEnv, color: "never"}
		root := a.newRootCmd()
		root.SetArgs([]string{"completion", shell})
		if err := root.Execute(); err != nil {
			t.Fatalf("completion %s: %v", shell, err)
		}
		if !strings.Contains(readFile(t, stdout), line) {
			t.Errorf("completion %s lacks %q", shell, line)
		}
	}
}

// sqd --help sorts its commands into groups, and every visible command is in one.
func TestHelp_GroupsEveryCommand(t *testing.T) {
	root := (&app{getenv: func(string) string { return "" }}).newRootCmd()
	ids := map[string]bool{}
	for _, g := range root.Groups() {
		ids[g.ID] = true
	}
	for _, c := range root.Commands() {
		if c.IsAvailableCommand() && !ids[c.GroupID] {
			t.Errorf("%s is in no group", c.Name())
		}
	}
}

// After the name of any command, Tab never offers file names: a command without arguments
// offers only its subcommands or nothing, and its flags after "-" (ADR 0041). Only flag
// values that are paths (--dir, --profile) complete files.
func TestCompletion_NoFilesAfterAnyCommand(t *testing.T) {
	var paths [][]string
	var walk func(*cobra.Command, []string)
	walk = func(c *cobra.Command, path []string) {
		if c.Hidden || c.Name() == "help" {
			return
		}
		paths = append(paths, path)
		for _, sub := range c.Commands() {
			walk(sub, append(slices.Clone(path), sub.Name()))
		}
	}
	walk((&app{getenv: noEnv}).newRootCmd(), nil)
	for _, path := range paths {
		stdout := tempFile(t, "stdout")
		a := &app{stdout: stdout, stderr: tempFile(t, "stderr"), getenv: noEnv, color: "never"}
		root := a.newRootCmd()
		root.SetOut(stdout)
		root.SetArgs(append(append([]string{cobra.ShellCompRequestCmd}, path...), ""))
		if err := root.Execute(); err != nil {
			t.Fatalf("%v: %v", path, err)
		}
		out := strings.TrimSpace(readFile(t, stdout))
		last := out[strings.LastIndex(out, "\n")+1:]
		d, err := strconv.Atoi(strings.TrimPrefix(last, ":"))
		if err != nil || cobra.ShellCompDirective(d)&cobra.ShellCompDirectiveNoFileComp == 0 {
			t.Errorf("sqd %s <Tab> may offer file names: %q", strings.Join(path, " "), last)
		}
	}
}
