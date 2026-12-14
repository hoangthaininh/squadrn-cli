package cli

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

// newHelpCmd replaces cobra's help command, which prints the root help and exits 0 for an
// unknown topic; here an unknown topic is a usage error, like an unknown command.
func newHelpCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "help [command]",
		Short:   msg.Text("help.help.short", nil),
		Example: msg.Text("help.help.examples", nil),
		// cobra adds the help command when the tree runs, after wireCompletion.
		ValidArgsFunction: commandChoices,
		RunE: func(cmd *cobra.Command, args []string) error {
			target, rest, err := cmd.Root().Find(args)
			if err != nil {
				return unknownCommand(cmd.Root(), args)
			}
			if len(rest) > 0 {
				return unknownCommand(target, rest)
			}
			// Flags of a command that has not run yet lack -h until initialized, as cobra's own help does.
			target.InitDefaultHelpFlag()
			return target.Help()
		},
	}
}

// renderHelp prints every --help in one layout: description, Usage, Examples, Commands,
// Flags (local and global together) and a link to the docs. It writes through the Printer,
// which keeps a failed write for Execute to report, since cobra's help function returns
// nothing.
func (a *app) renderHelp(cmd *cobra.Command, args []string) {
	a.command = commandPath(cmd)
	// --help after a name that is no command of cmd: the same error as without --help.
	if len(args) > 0 && cmd.HasAvailableSubCommands() {
		if rest := cmd.Flags().Args(); len(rest) > 0 {
			a.helpErr = unknownCommand(cmd, rest)
			return
		}
	}
	p := a.printer()
	var b strings.Builder
	b.WriteString(cmd.Short + "\n")

	section(&b, msg.Text("help.usage", nil))
	line := cmd.UseLine()
	if cmd.HasAvailableSubCommands() {
		line = msg.Text("help.usage_line", map[string]string{"command": cmd.CommandPath()})
	}
	// The usage line starts with the program name, the product name of the help.
	name := cmd.Root().Name()
	b.WriteString("  " + p.Brand(name) + strings.TrimPrefix(line, name) + "\n")

	if cmd.Example != "" {
		section(&b, msg.Text("help.examples", nil))
		for _, line := range alignExamples(cmd.Example) {
			b.WriteString("  " + line + "\n")
		}
	}

	if cmd.HasAvailableSubCommands() {
		width := 0
		for _, c := range cmd.Commands() {
			if c.IsAvailableCommand() {
				width = max(width, len(c.Name()))
			}
		}
		list := func(keep func(*cobra.Command) bool) {
			for _, c := range cmd.Commands() {
				if c.IsAvailableCommand() && keep(c) {
					fmt.Fprintf(&b, "  %-*s  %s\n", width, c.Name(), strings.TrimSuffix(c.Short, "."))
				}
			}
		}
		if groups := cmd.Groups(); len(groups) > 0 {
			// sqd --help: one section per group, in the order of commandGroups.
			for _, g := range groups {
				section(&b, g.Title)
				list(func(c *cobra.Command) bool { return c.GroupID == g.ID })
			}
		} else {
			section(&b, msg.Text("help.commands", nil))
			list(func(*cobra.Command) bool { return true })
		}
	}

	flags := pflag.NewFlagSet(cmd.Name(), pflag.ContinueOnError)
	flags.AddFlagSet(cmd.LocalFlags())
	flags.AddFlagSet(cmd.InheritedFlags())
	if flags.HasAvailableFlags() {
		section(&b, msg.Text("help.flags", nil))
		b.WriteString(flags.FlagUsages())
	}

	// One folder for every command: a link to the command's own page would pass 80 columns.
	b.WriteString("\n" + msg.Text("help.docs", map[string]string{"url": msg.Text("help.docs_url", nil)}) + "\n")

	p.Help(b.String())
}

// exampleGap splits an example into its command and its description: two spaces or more.
var exampleGap = regexp.MustCompile(`^(.*?\S) {2,}(\S.*)$`)

// alignExamples lines up the descriptions of the examples one column after the longest
// command that has one, so the catalog needs no padding that could drift. A command without
// a description keeps its own line.
func alignExamples(examples string) []string {
	lines := strings.Split(examples, "\n")
	type pair struct{ command, text string }
	pairs := make([]pair, len(lines))
	width := 0
	for i, line := range lines {
		m := exampleGap.FindStringSubmatch(line)
		if m == nil {
			pairs[i] = pair{command: line}
			continue
		}
		pairs[i] = pair{m[1], m[2]}
		width = max(width, len(m[1]))
	}
	out := make([]string, len(lines))
	for i, pr := range pairs {
		if pr.text == "" {
			out[i] = pr.command
			continue
		}
		out[i] = fmt.Sprintf("%-*s  %s", width, pr.command, pr.text)
	}
	return out
}

func section(b *strings.Builder, title string) {
	b.WriteString("\n" + title + "\n")
}

// referenceFile is the page of docs/reference that make docs writes for cmd: the command
// path joined by underscores, such as sqd_account_add.md.
func referenceFile(cmd *cobra.Command) string {
	return strings.ReplaceAll(cmd.CommandPath(), " ", "_") + ".md"
}
