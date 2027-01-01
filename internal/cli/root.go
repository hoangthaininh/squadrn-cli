// Package cli implements the sqd command tree.
package cli

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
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
	args                  []string
	cmd                   *cobra.Command // the command run, known once it returned
	helpErr               error          // an unknown command named with --help, reported instead of the help
	p                     *ui.Printer
	isTerminal            func(*os.File) bool // nil: the real check; tests answer questions through it
	newShell              bool                // init added a shell line; its guide says to open a new shell
	guideSteps            []string            // steps init's guide leaves to the user, such as a push
}

// colorChoices are the values of --color.
var colorChoices = []string{"auto", "always", "never"}

// colorFlag is the value of --color; pflag rejects anything else while parsing, so the check
// also covers --help, which skips the commands' run hooks.
type colorFlag string

func (c *colorFlag) String() string { return string(*c) }
func (c *colorFlag) Type() string   { return "when" }

func (c *colorFlag) Set(v string) error {
	if slices.Contains(colorChoices, v) {
		*c = colorFlag(v)
		return nil
	}
	return choiceError{msg.Text("usage.color_choices", nil), colorChoices}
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
		return choiceError{msg.Text("usage.bool_choices", nil), []string{"true", "false"}}
	}
	if on {
		*n.color = "never"
	}
	return nil
}

// stdoutErr reports a failed write of a command's result, such as a closed pipe or a full
// disk, as state.io_failed instead of an internal error.
func stdoutErr(err error) error {
	return msg.IOError(msg.Text("io.write", nil), msg.Text("io.stdout", nil), err)
}

// exitCode ends a command that printed its own error with that exit code.
type exitCode int

func (e exitCode) Error() string { return "exit " + strconv.Itoa(int(e)) }

// choiceError is a flag value error: a catalog sentence naming the valid values, and the
// values, so a near miss such as --color nevr is suggested with the command corrected.
type choiceError struct {
	why    string
	values []string
}

func (c choiceError) Error() string { return c.why }

// Execute runs the command tree with args (without the program name) and returns the exit code.
func Execute(args []string, stdin, stdout, stderr *os.File, getenv func(string) string) int {
	a := &app{stdin: stdin, stdout: stdout, stderr: stderr, getenv: getenv, args: args}
	root := a.newRootCmd()
	root.SetArgs(args)
	root.SetIn(stdin)
	root.SetOut(stdout)
	root.SetErr(stderr)
	writes := state.Writes()
	cmd, err := root.ExecuteC()
	if cmd != nil && cmd.Name() != cobra.ShellCompRequestCmd {
		a.cmd, a.command = cmd, commandPath(cmd) // also for errors raised before any run hook
	}
	if err == nil {
		err = a.helpErr
	}
	if err != nil && cmd != nil {
		err = cobraError(cmd, err)
	}
	if err == nil && a.p != nil {
		err = a.p.Err() // output lost to a full disk or a closed terminal is not success
	}
	return a.exit(err, writes)
}

// cobraError turns an error cobra raised after the flags parsed, which carries its own
// English text, into usage.invalid: a group of flags that cannot be used together. Any
// other error is returned as it is.
func cobraError(cmd *cobra.Command, err error) error {
	var e *msg.Error
	if errors.As(err, &e) || errors.As(err, new(exitCode)) || errors.Is(err, ui.ErrCancelled) || errors.Is(err, ui.ErrDeclined) {
		return err
	}
	if cmd.ValidateFlagGroups() == nil {
		return err
	}
	for _, group := range exclusiveGroups(cmd) {
		var set []string
		for _, name := range group {
			if f := cmd.Flags().Lookup(name); f != nil && f.Changed {
				set = append(set, "--"+name)
			}
		}
		if len(set) > 1 {
			return usageWhy(cmd, msg.Text("usage.flags_exclusive", map[string]string{"flags": joinAnd(set)}), msg.Text("usage.why_flags_exclusive", nil))
		}
	}
	return usage(cmd, msg.Text("usage.flag_error", nil), "")
}

// exclusiveGroups are the groups of flags cmd marks mutually exclusive, as cobra records them.
func exclusiveGroups(cmd *cobra.Command) [][]string {
	const annotation = "cobra_annotation_mutually_exclusive"
	seen := map[string]bool{}
	var out [][]string
	cmd.Flags().VisitAll(func(f *pflag.Flag) {
		for _, g := range f.Annotations[annotation] {
			if !seen[g] {
				seen[g] = true
				out = append(out, strings.Fields(g))
			}
		}
	})
	return out
}

// joinAnd joins names as "a and b", or "a, b and c".
func joinAnd(names []string) string {
	if len(names) == 1 {
		return names[0]
	}
	return msg.Text("usage.and", map[string]string{"first": strings.Join(names[:len(names)-1], ", "), "second": names[len(names)-1]})
}

// retryLine is the command line after "sqd" that answers yes: the arguments as typed,
// quoted for a shell, with --yes before any "--".
func retryLine(args []string) string {
	words := make([]string, 0, len(args)+1)
	added := false
	for _, arg := range args {
		if arg == "--" && !added {
			words = append(words, "--yes")
			added = true
		}
		words = append(words, shellWord(arg))
	}
	if !added {
		words = append(words, "--yes")
	}
	return strings.Join(words, " ")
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
	case errors.Is(err, ui.ErrDeclined):
		// A no is not an interrupt: 130 stays for Ctrl+C.
		if state.Writes() == writes {
			a.printer().Cancelled()
		}
		return exitError
	}
	err = withProblems(err)
	var e *msg.Error
	if errors.As(err, &e) {
		a.correct(e)
		if e.Code == "state.io_failed" && state.Writes() == writes {
			// "recorded any changes it had already made" would alarm after a dry run.
			e.Args["unchanged"] = "true"
		}
	}
	a.printer().Error(err)
	if e != nil {
		return msg.ExitCode(e.Code)
	}
	return exitError
}

// correct gives a usage error that suggests a name the command line with that name in place
// of the mistyped one as the command to run; the help stays the fallback when the mistyped
// word is not among the arguments as typed.
func (a *app) correct(e *msg.Error) {
	wrong, right := e.Args["wrong"], e.Args["suggestion"]
	if e.Code != "usage.invalid" || wrong == "" || right == "" || e.Args["fix"] != "" {
		return
	}
	// The word may stand more than once: as the command, as a name, as the value of a flag. The
	// flag's own is meant when the error is about a flag, else the first that is none of the
	// others; failing that, the first at all.
	flag, path := e.Args["wrong_flag"], strings.Fields(e.Args["command"])
	best, bestRank, word := -1, 3, ""
	for i, arg := range a.args {
		if len(path) > 0 && arg == path[0] {
			path = path[1:]
			continue // the command itself, which was right
		}
		fixed, valueOf := "", ""
		switch {
		case arg == wrong:
			fixed = right
			if i > 0 && a.takesValue(a.args[i-1]) {
				valueOf = a.args[i-1]
			}
		case strings.HasPrefix(wrong, "-") && strings.HasPrefix(arg, wrong+"="):
			fixed = right + strings.TrimPrefix(arg, wrong)
		case !strings.HasPrefix(wrong, "-") && strings.HasPrefix(arg, "--") && strings.HasSuffix(arg, "="+wrong):
			fixed = strings.TrimSuffix(arg, wrong) + right
			valueOf = strings.TrimSuffix(arg, "="+wrong)
		default:
			continue
		}
		rank := 2
		if valueOf == flag {
			rank = 1
		}
		if rank < bestRank {
			best, bestRank, word = i, rank, fixed
		}
	}
	if best < 0 {
		return
	}
	removes := slices.Contains([]string{"account remove", "workspace remove", "account purge"}, e.Args["command"]) && !strings.HasPrefix(wrong, "-")
	words := []string{"sqd"}
	for i, arg := range a.args {
		if i == best {
			arg = word
		}
		// A guess at what to delete is confirmed, whatever was typed.
		if removes && (arg == "-y" || arg == "--yes" || strings.HasPrefix(arg, "--yes=")) {
			continue
		}
		words = append(words, shellWord(arg))
	}
	e.Args["fix"] = strings.Join(words, " ")
}

// takesValue reports whether arg is a flag of the command run whose value is the next word.
func (a *app) takesValue(arg string) bool {
	if a.cmd == nil || !strings.HasPrefix(arg, "-") || strings.Contains(arg, "=") {
		return false
	}
	f := a.cmd.Flags().Lookup(strings.TrimPrefix(arg, "--"))
	if !strings.HasPrefix(arg, "--") && len(arg) == 2 {
		f = a.cmd.Flags().ShorthandLookup(arg[1:])
	}
	return f != nil && f.NoOptDefVal == ""
}

// inFlag tells correct that err is about the value of flag, such as "--claude".
func inFlag(err error, flag string) error {
	var e *msg.Error
	if errors.As(err, &e) && e.Args["wrong"] != "" {
		e.Args["wrong_flag"] = flag
	}
	return err
}

// withProblems returns a profile.invalid error with the problems of the profile attached, so
// text and JSON both list them; any other error is returned as it is.
func withProblems(err error) error {
	var invalid *profile.ValidationError
	if !errors.As(err, &invalid) {
		return err
	}
	e := msg.New("profile.invalid", map[string]string{"count": strconv.Itoa(len(invalid.Problems))})
	for _, pr := range invalid.Problems {
		e.Problems = append(e.Problems, msg.Problem{Path: pr.Path, Message: pr.Message})
	}
	return e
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
			Retry:   retryLine(a.args),
			Home:    a.getenv("HOME"),
			Getenv:  a.getenv,

			IsTerminal: a.isTerminal,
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
				return nil // cobra's own command, which the scripts of sqd completion call
			}
			a.command = commandPath(cmd)
			if home := a.getenv("SQUADRN_HOME"); home != "" && !filepath.IsAbs(home) && !hidden(cmd) {
				a.printer().WarnLine(msg.Text("config.relative_home", map[string]string{"value": home}))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			if v, _ := cmd.Flags().GetBool("version"); v {
				return a.runVersion(cmd)
			}
			return a.runStatus(cmd)
		},
	}
	// sqd --version and -v print what sqd version prints, as claude -v does (ADR 0042).
	root.Flags().BoolP("version", "v", false, msg.Text("help.flag.version", nil))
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
	root.SetHelpCommand(a.newHelpCmd())
	root.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error {
		a.command = commandPath(cmd)
		// --json after the flag that failed was never parsed; the error still honors it.
		if cmd.Flags().Lookup("json") != nil && wantsJSON(a.args) {
			a.json = true
		}
		return flagError(cmd, err)
	})
	root.AddCommand(a.newVersionCmd(), a.newDoctorCmd(), a.newSyncCmd(), a.newEnvCmd(), a.newRunCmd(), a.newUseCmd(), a.newWhichCmd(), a.newStatuslineCmd(),
		a.newInitCmd(), a.newProfileCmd(), a.newWorkspaceCmd(), a.newAgentCmd(), a.newAccountCmd(), a.newIDECmd(), a.newSecretCmd(), a.newSelfCmd(), a.newInternalCmd(),
		a.newCompletionCmd())
	root.AddCommand(a.newUsageCmd(), a.newPsCmd(), a.newStartCmd())
	// Every level suggests the same way: "account lst" finds list as "lst" finds nothing else.
	var near func(*cobra.Command)
	near = func(c *cobra.Command) {
		c.SuggestionsMinimumDistance = root.SuggestionsMinimumDistance
		for _, sub := range c.Commands() {
			near(sub)
		}
	}
	near(root)
	flagGroupsFirst(root)
	groupCommands(root)
	a.wireCompletion(root)
	return root
}

// flagGroupsFirst makes every command report flags that cannot go together before it checks
// its arguments: cobra checks arguments first, so "use --reset --continue" blamed the missing
// account instead of the pair of flags.
func flagGroupsFirst(c *cobra.Command) {
	check := c.Args
	c.Args = func(cmd *cobra.Command, args []string) error {
		if err := cmd.ValidateFlagGroups(); err != nil {
			return cobraError(cmd, err)
		}
		if check == nil {
			return nil // cobra's default for a nil Args accepts any arguments
		}
		return check(cmd, args)
	}
	for _, sub := range c.Commands() {
		flagGroupsFirst(sub)
	}
}

// commandGroups sort the top-level commands of sqd --help by what they are for (ADR 0041):
// what a day of work uses, what sets up the machine and the profile, and the rest.
var commandGroups = []struct {
	id, title string
	names     []string
}{
	{"daily", msg.Text("help.group.daily", nil), []string{"start", "run", "use", "which", "doctor", "usage", "ps"}},
	{"setup", msg.Text("help.group.setup", nil), []string{"init", "sync", "profile", "agent", "account", "workspace", "ide", "secret"}},
	{"other", msg.Text("help.group.other", nil), []string{"env", "completion", "version", "self", "help"}},
}

// groupCommands puts each top-level command in its group; a command no group names stays
// in "other", so a new command still shows.
func groupCommands(root *cobra.Command) {
	for _, g := range commandGroups {
		root.AddGroup(&cobra.Group{ID: g.id, Title: g.title})
	}
	group := map[string]string{}
	for _, g := range commandGroups {
		for _, name := range g.names {
			group[name] = g.id
		}
	}
	for _, c := range root.Commands() {
		if id, ok := group[c.Name()]; ok {
			c.GroupID = id
		} else {
			c.GroupID = "other"
		}
	}
	root.SetHelpCommandGroupID("other")
}

// wantsJSON reports whether --json is among args, before any "--".
func wantsJSON(args []string) bool {
	for _, arg := range args {
		switch arg {
		case "--":
			return false
		case "--json", "--json=true":
			return true
		}
	}
	return false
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
		flag := flagName(notExist.GetSpecifiedName(), notExist.GetSpecifiedShortnames())
		detail := msg.Text("usage.unknown_flag", map[string]string{"flag": flag})
		if s := nearFlag(cmd, notExist.GetSpecifiedName()); s != "" && notExist.GetSpecifiedShortnames() == "" {
			return suggest(cmd, detail, flag, s)
		}
		return usage(cmd, detail, "")
	case errors.As(err, &needValue):
		return usage(cmd, msg.Text("usage.flag_needs_value", map[string]string{"flag": flagName(needValue.GetSpecifiedName(), needValue.GetSpecifiedShortnames())}), "")
	case errors.As(err, &badValue):
		detail := msg.Text("usage.invalid_value", map[string]string{"value": badValue.GetValue(), "flag": "--" + badValue.GetFlag().Name})
		why := ""
		if errors.As(err, &choice) {
			if s := nearest(badValue.GetValue(), choice.values); s != "" {
				return suggest(cmd, detail, badValue.GetValue(), s)
			}
			why = choice.why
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

// nearFlag is the long flag of cmd nearest to name, as --name, or "" when none is within two
// edits or starts with name.
func nearFlag(cmd *cobra.Command, name string) string {
	if name == "" {
		return ""
	}
	var names []string
	cmd.Flags().VisitAll(func(f *pflag.Flag) {
		if !f.Hidden {
			names = append(names, f.Name)
		}
	})
	if s := nearest(name, names); s != "" {
		return "--" + s
	}
	for _, n := range names {
		if len(name) > 1 && strings.HasPrefix(n, name) {
			return "--" + n
		}
	}
	return ""
}

// suggest is usage with right suggested for the mistyped wrong; Execute makes the Run: line
// the command as typed with right in place of wrong.
func suggest(cmd *cobra.Command, detail, wrong, right string) error {
	return msg.New("usage.invalid", map[string]string{
		"detail":     detail,
		"command":    commandPath(cmd),
		"suggestion": right,
		"wrong":      wrong,
	})
}

// unknownName refuses a name the profile does not have: the nearest of names is suggested,
// with the command corrected; without one, why says what to check and list is the command
// that lists the names.
func unknownName(cmd *cobra.Command, detail, name string, names []string, why, list string) error {
	if s := nearest(name, names); s != "" {
		return suggest(cmd, detail, name, s)
	}
	return msg.New("usage.invalid", map[string]string{
		"detail":  detail,
		"command": commandPath(cmd),
		"why":     why,
		"fix":     list,
	})
}

// unknownValue refuses a value outside values for flag, suggesting the nearest one with the
// command corrected; without one, why names the valid values.
func unknownValue(cmd *cobra.Command, flag, value string, values []string, why string) error {
	detail := msg.Text("usage.invalid_value", map[string]string{"value": value, "flag": flag})
	if s := nearest(value, values); s != "" {
		return inFlag(suggest(cmd, detail, value, s), flag)
	}
	return usageWhy(cmd, detail, why)
}

// usageWhy is usage with a reason sentence from the catalog instead of the default one.
func usageWhy(cmd *cobra.Command, detail, why string) error {
	return msg.New("usage.invalid", map[string]string{
		"detail":  detail,
		"command": commandPath(cmd),
		"why":     why,
	})
}

// hidden reports whether cmd or a parent is hidden: commands other programs run, such as a
// hook, whose output must stay as they expect.
func hidden(cmd *cobra.Command) bool {
	for c := cmd; c != nil; c = c.Parent() {
		if c.Hidden {
			return true
		}
	}
	return false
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
		return suggest(cmd, msg.Text("usage.unknown_command", map[string]string{"name": name}), name, s)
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
		// help wins a tie, "helo" being as near to "self" as to "help", and a prefix of it:
		// "h" is nearer to "ps", and meant help.
		if nearHelp && (strings.HasPrefix(help, lower) || levenshtein(lower, help) <= levenshtein(lower, s)) {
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
