package cli

import (
	"fmt"
	"io"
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
// Flags (local and global together) and a link to the docs. Cobra's help function returns
// nothing, so a failed write is kept for Execute to report.
func (a *app) renderHelp(cmd *cobra.Command, _ []string) {
	var b strings.Builder
	b.WriteString(cmd.Short + "\n")

	section(&b, msg.Text("help.usage", nil))
	if cmd.HasAvailableSubCommands() {
		b.WriteString("  " + msg.Text("help.usage_line", map[string]string{"command": cmd.CommandPath()}) + "\n")
	} else {
		fmt.Fprintf(&b, "  %s\n", cmd.UseLine())
	}

	if cmd.Example != "" {
		section(&b, msg.Text("help.examples", nil))
		for _, line := range strings.Split(cmd.Example, "\n") {
			b.WriteString("  " + line + "\n")
		}
	}

	if cmd.HasAvailableSubCommands() {
		section(&b, msg.Text("help.commands", nil))
		width := 0
		for _, c := range cmd.Commands() {
			if c.IsAvailableCommand() {
				width = max(width, len(c.Name()))
			}
		}
		for _, c := range cmd.Commands() {
			if c.IsAvailableCommand() {
				fmt.Fprintf(&b, "  %-*s  %s\n", width, c.Name(), strings.TrimSuffix(c.Short, "."))
			}
		}
	}

	flags := pflag.NewFlagSet(cmd.Name(), pflag.ContinueOnError)
	flags.AddFlagSet(cmd.LocalFlags())
	flags.AddFlagSet(cmd.InheritedFlags())
	if flags.HasAvailableFlags() {
		section(&b, msg.Text("help.flags", nil))
		b.WriteString(flags.FlagUsages())
	}

	url := msg.Text("help.docs_url", nil)
	if path := commandPath(cmd); path != "" {
		url += "#" + strings.ReplaceAll(path, " ", "-")
	}
	b.WriteString("\n" + msg.Text("help.docs", map[string]string{"url": url}) + "\n")

	if _, err := io.WriteString(cmd.OutOrStdout(), b.String()); err != nil && a.helpErr == nil {
		a.helpErr = stdoutErr(err)
	}
}

func section(b *strings.Builder, title string) {
	b.WriteString("\n" + title + "\n")
}
