// Package cli implements the sqd command tree.
package cli

import (
	"errors"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/ui"
)

const (
	exitOK          = 0
	exitError       = 1
	exitInterrupted = 130
)

// app carries the process environment and the global flags into every command.
type app struct {
	stdin, stdout, stderr *os.File
	getenv                func(string) string
	color                 colorFlag
	noColor               bool
}

// colorFlag is the value of --color; pflag rejects anything else while parsing, so the check
// also covers --help, which skips the commands' run hooks.
type colorFlag string

func (c *colorFlag) String() string { return string(*c) }
func (c *colorFlag) Type() string   { return "when" }

func (c *colorFlag) Set(v string) error {
	switch v {
	case "auto", "always", "never":
		*c = colorFlag(v)
		return nil
	}
	return errors.New(msg.Text("usage.color_choices", nil))
}

// Execute runs the command tree with args (without the program name) and returns the exit code.
func Execute(args []string, stdin, stdout, stderr *os.File, getenv func(string) string) int {
	a := &app{stdin: stdin, stdout: stdout, stderr: stderr, getenv: getenv}
	root := a.newRootCmd()
	root.SetArgs(args)
	root.SetIn(stdin)
	root.SetOut(stdout)
	root.SetErr(stderr)
	err := root.Execute()
	switch {
	case err == nil:
		return exitOK
	case errors.Is(err, ui.ErrCancelled):
		_, _ = stderr.WriteString(msg.Text("cancelled", nil) + "\n")
		return exitInterrupted
	}
	a.printer("").Error(err)
	var e *msg.Error
	if errors.As(err, &e) {
		return msg.ExitCode(e.Code)
	}
	return exitError
}

func (a *app) printer(command string) *ui.Printer {
	color := string(a.color)
	if a.noColor {
		color = "never"
	}
	return ui.New(a.stdout, a.stderr, ui.Options{
		Stdin:   a.stdin,
		Color:   color,
		Command: command,
		Home:    a.getenv("HOME"),
		Getenv:  a.getenv,
	})
}

func (a *app) newRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:           "sqd",
		Short:         msg.Text("help.root.short", nil),
		Example:       msg.Text("help.root.examples", nil),
		Args:          unknownCommand,
		SilenceErrors: true,
		SilenceUsage:  true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	flags := root.PersistentFlags()
	flags.BoolP("help", "h", false, msg.Text("help.flag.help", nil))
	a.color = "auto"
	flags.Var(&a.color, "color", msg.Text("help.flag.color", nil))
	flags.BoolVar(&a.noColor, "no-color", false, msg.Text("help.flag.no_color", nil))
	root.SuggestionsMinimumDistance = 2
	root.CompletionOptions.DisableDefaultCmd = true
	root.SetHelpFunc(renderHelp)
	root.SetHelpCommand(newHelpCmd())
	root.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error {
		return usage(cmd, err.Error(), "")
	})
	root.AddCommand(newVersionCmd())
	return root
}

// usage returns usage.invalid for cmd; the Run: line points at that command's help.
func usage(cmd *cobra.Command, detail, suggestion string) error {
	return msg.New("usage.invalid", map[string]string{
		"detail":     detail,
		"command":    commandPath(cmd),
		"suggestion": suggestion,
	})
}

// commandPath is the command path without the program name: "" for the root, "version".
func commandPath(cmd *cobra.Command) string {
	return strings.TrimSpace(strings.TrimPrefix(cmd.CommandPath(), cmd.Root().Name()))
}

// unknownCommand rejects positional arguments on a command that takes none, suggesting the
// nearest subcommand name like cobra's own legacy check.
func unknownCommand(cmd *cobra.Command, args []string) error {
	if len(args) == 0 {
		return nil
	}
	suggestion := ""
	if s := cmd.SuggestionsFor(args[0]); len(s) > 0 {
		suggestion = s[0]
	}
	return usage(cmd, msg.Text("usage.unknown_command", map[string]string{"name": args[0]}), suggestion)
}
