// Package cli implements the sqd command tree.
package cli

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
	"github.com/hoangthaininh/squadrn-cli/internal/ui"
)

const (
	exitOK          = 0
	exitError       = 1
	exitInterrupted = 130
)

// app carries the process environment and the global flags into every command. It owns the
// one Printer of the run, so every line goes through the same modes and the same input.
type app struct {
	stdin, stdout, stderr *os.File
	getenv                func(string) string
	color                 colorFlag
	json                  bool   // --json, on the commands that have it
	yes, quiet            bool   // --yes and --quiet, on the commands that have them
	command               string // command path after "sqd", known once flags are parsed
	p                     *ui.Printer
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
	return choiceError(msg.Text("usage.color_choices", nil))
}

// noColorFlag is --no-color: it writes "never" into the --color value, so whichever of the
// two flags comes last wins.
type noColorFlag struct{ color *colorFlag }

func (n noColorFlag) String() string   { return "false" }
func (n noColorFlag) Type() string     { return "bool" }
func (n noColorFlag) IsBoolFlag() bool { return true }

func (n noColorFlag) Set(v string) error {
	on, err := strconv.ParseBool(v)
	if err != nil {
		return choiceError(msg.Text("usage.bool_choices", nil))
	}
	if on {
		*n.color = "never"
	}
	return nil
}

// stdoutErr reports a failed write of a command's result, such as a closed pipe or a full
// disk, as state.io_failed instead of an internal error.
func stdoutErr(err error) error {
	return state.IOError(msg.Text("io.write", nil), msg.Text("io.stdout", nil), err)
}

// exitCode ends a command that printed its own error with that exit code.
type exitCode int

func (e exitCode) Error() string { return "exit " + strconv.Itoa(int(e)) }

// choiceError is a flag value error holding a catalog sentence that names the valid values.
type choiceError string

func (c choiceError) Error() string { return string(c) }

// Execute runs the command tree with args (without the program name) and returns the exit code.
func Execute(args []string, stdin, stdout, stderr *os.File, getenv func(string) string) int {
	a := &app{stdin: stdin, stdout: stdout, stderr: stderr, getenv: getenv}
	root := a.newRootCmd()
	root.SetArgs(args)
	root.SetIn(stdin)
	root.SetOut(stdout)
	root.SetErr(stderr)
	writes := state.Writes()
	cmd, err := root.ExecuteC()
	if cmd != nil && cmd.Name() != cobra.ShellCompRequestCmd {
		a.command = commandPath(cmd) // also for errors raised before any run hook
	}
	if err == nil && a.p != nil {
		err = a.p.Err() // output lost to a full disk or a closed terminal is not success
	}
	return a.exit(err, writes)
}

// exit reports err and returns the exit code; writes is state.Writes() before the command ran.
func (a *app) exit(err error, writes int64) int {
	var code exitCode
	switch {
	case err == nil:
		return exitOK
	case errors.As(err, &code):
		return int(code) // the command already reported its failure, as the launcher does
	case errors.Is(err, ui.ErrCancelled):
		// Say that nothing changed only when it is true.
		if state.Writes() == writes {
			a.printer().Cancelled()
		}
		return exitInterrupted
	}
	var invalid *profile.ValidationError
	if errors.As(err, &invalid) {
		for _, pr := range invalid.Problems {
			a.printer().Problem(pr.Path, pr.Message)
		}
	}
	a.printer().Error(err)
	var e *msg.Error
	if errors.As(err, &e) {
		return msg.ExitCode(e.Code)
	}
	return exitError
}

// printer returns the Printer of this run, made on first use, after the flags are parsed.
func (a *app) printer() *ui.Printer {
	if a.p == nil {
		a.p = ui.New(a.stdout, a.stderr, ui.Options{
			Stdin:   a.stdin,
			Color:   string(a.color),
			JSON:    a.json,
			Quiet:   a.quiet,
			Yes:     a.yes,
			Command: a.command,
			Home:    a.getenv("HOME"),
			Getenv:  a.getenv,
		})
	}
	return a.p
}

func (a *app) newRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:           "sqd",
		Short:         msg.Text("help.root.short", nil),
		Example:       msg.Text("help.root.examples", nil),
		Args:          unknownCommand,
		SilenceErrors: true,
		SilenceUsage:  true,
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			if cmd.Name() == cobra.ShellCompRequestCmd {
				// Cobra adds this hidden command on its own; shell completion has its own
				// milestone, and until then the name is as unknown as any other.
				return unknownCommand(cmd.Root(), []string{cmd.CalledAs()})
			}
			a.command = commandPath(cmd)
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	flags := root.PersistentFlags()
	flags.BoolP("help", "h", false, msg.Text("help.flag.help", nil))
	a.color = "auto"
	flags.Var(&a.color, "color", msg.Text("help.flag.color", nil))
	flags.Var(noColorFlag{&a.color}, "no-color", msg.Text("help.flag.no_color", nil))
	flags.Lookup("no-color").NoOptDefVal = "true"
	// Every PersistentPreRun up the tree runs, so a subcommand's own hook cannot skip root's.
	cobra.EnableTraverseRunHooks = true
	root.SuggestionsMinimumDistance = 2
	root.CompletionOptions.DisableDefaultCmd = true
	root.SetHelpFunc(a.renderHelp)
	root.SetHelpCommand(newHelpCmd())
	root.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error {
		a.command = commandPath(cmd)
		return flagError(cmd, err)
	})
	root.AddCommand(a.newVersionCmd(), a.newDoctorCmd(), a.newSyncCmd(), a.newEnvCmd(), a.newRunCmd(), a.newWhichCmd(), a.newStatuslineCmd(),
		a.newInitCmd(), a.newProfileCmd(), a.newWorkspaceCmd(), a.newAccountCmd(), a.newIDECmd(), a.newSecretCmd(), a.newSelfCmd(), a.newInternalCmd())
	return root
}

// flagError turns a pflag parse error into usage.invalid with a detail from the catalog, so
// no text of the flag library reaches the user.
func flagError(cmd *cobra.Command, err error) error {
	var (
		notExist  *pflag.NotExistError
		needValue *pflag.ValueRequiredError
		badValue  *pflag.InvalidValueError
		badSyntax *pflag.InvalidSyntaxError
		choice    choiceError
	)
	switch {
	case errors.As(err, &notExist):
		return usage(cmd, msg.Text("usage.unknown_flag", map[string]string{"flag": flagName(notExist.GetSpecifiedName(), notExist.GetSpecifiedShortnames())}), "")
	case errors.As(err, &needValue):
		return usage(cmd, msg.Text("usage.flag_needs_value", map[string]string{"flag": flagName(needValue.GetSpecifiedName(), needValue.GetSpecifiedShortnames())}), "")
	case errors.As(err, &badValue):
		detail := msg.Text("usage.invalid_value", map[string]string{"value": badValue.GetValue(), "flag": "--" + badValue.GetFlag().Name})
		why := ""
		if errors.As(err, &choice) {
			why = choice.Error()
		}
		return usageWhy(cmd, detail, why)
	case errors.As(err, &badSyntax):
		return usage(cmd, msg.Text("usage.bad_flag_syntax", map[string]string{"flag": badSyntax.GetSpecifiedFlag()}), "")
	}
	// A parse error of a kind added by a later pflag is still a usage error, exit 2.
	return usage(cmd, msg.Text("usage.flag_error", nil), "")
}

// flagName spells a flag as the user typed it. In a shorthand group, pflag passes the rest
// of the group from the failing flag on; its first rune, not pflag's single byte, is the flag.
func flagName(name, shorthands string) string {
	if shorthands != "" {
		r, _ := utf8.DecodeRuneInString(shorthands)
		return "-" + string(r)
	}
	return "--" + name
}

// usage returns usage.invalid for cmd; the Run: line points at that command's help.
func usage(cmd *cobra.Command, detail, suggestion string) error {
	return msg.New("usage.invalid", map[string]string{
		"detail":     detail,
		"command":    commandPath(cmd),
		"suggestion": suggestion,
	})
}

// usageWhy is usage with a reason sentence from the catalog instead of the default one.
func usageWhy(cmd *cobra.Command, detail, why string) error {
	return msg.New("usage.invalid", map[string]string{
		"detail":  detail,
		"command": commandPath(cmd),
		"why":     why,
	})
}

// commandPath is the command path without the program name: "" for the root, "version".
func commandPath(cmd *cobra.Command) string {
	return strings.TrimSpace(strings.TrimPrefix(cmd.CommandPath(), cmd.Root().Name()))
}

// unknownCommand rejects positional arguments on a command that takes none. On a command
// with subcommands the first one names an unknown command, with the nearest name suggested;
// elsewhere, or after "--", it is an unexpected argument.
func unknownCommand(cmd *cobra.Command, args []string) error {
	if len(args) == 0 {
		return nil
	}
	name := args[0]
	if !cmd.HasAvailableSubCommands() || cmd.ArgsLenAtDash() == 0 {
		return usageWhy(cmd, msg.Text("usage.unexpected_argument", map[string]string{"name": name}), msg.Text("usage.why_argument", nil))
	}
	if s := suggestion(cmd, name); s != "" {
		return usage(cmd, msg.Text("usage.unknown_command", map[string]string{"name": name}), s)
	}
	return usageWhy(cmd, msg.Text("usage.unknown_command", map[string]string{"name": name}), msg.Text("usage.why_command", nil))
}

// suggestion is the nearest command name to name, or "". Cobra's SuggestionsFor skips the
// help command, so it is measured here the same way: Levenshtein distance or a prefix.
func suggestion(cmd *cobra.Command, name string) string {
	if name == "" {
		return ""
	}
	const help = "help" // a subcommand of the root only
	lower := strings.ToLower(name)
	nearHelp := !cmd.HasParent() && name != help &&
		(strings.HasPrefix(help, lower) || levenshtein(lower, help) <= cmd.SuggestionsMinimumDistance)
	for _, s := range cmd.SuggestionsFor(name) {
		if s == name {
			continue
		}
		// help wins a tie: "helo" is as near to "self" as to "help", and meant help.
		if nearHelp && levenshtein(lower, help) <= levenshtein(lower, s) {
			return help
		}
		return s
	}
	if nearHelp {
		return help
	}
	return ""
}

// levenshtein is the edit distance between a and b, in runes.
func levenshtein(a, b string) int {
	x, y := []rune(a), []rune(b)
	row := make([]int, len(y)+1)
	for j := range row {
		row[j] = j
	}
	for i := 1; i <= len(x); i++ {
		prev := row[0]
		row[0] = i
		for j := 1; j <= len(y); j++ {
			cur := row[j]
			cost := 1
			if x[i-1] == y[j-1] {
				cost = 0
			}
			row[j] = min(row[j]+1, row[j-1]+1, prev+cost)
			prev = cur
		}
	}
	return row[len(y)]
}
