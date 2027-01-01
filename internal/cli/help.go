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
func (a *app) newHelpCmd() *cobra.Command {
	cmd := &cobra.Command{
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
			if a.json {
				return a.printer().JSON(a.command, helpJSON(target), nil)
			}
			// Flags of a command that has not run yet lack -h until initialized, as cobra's own help does.
			target.InitDefaultHelpFlag()
			return target.Help()
		},
	}
	a.jsonFlag(cmd)
	return cmd
}

// commandJSON is one command in sqd help --json: what --help shows, for scripts and agents
// that build a command line (ADR 0049).
type commandJSON struct {
	Path     string        `json:"path"`
	Short    string        `json:"short"`
	Usage    string        `json:"usage"`
	Group    string        `json:"group,omitempty"`
	Aliases  []string      `json:"aliases"`
	Examples []string      `json:"examples"`
	Flags    []flagJSON    `json:"flags"`
	Commands []commandJSON `json:"commands"`
}

type flagJSON struct {
	Name      string `json:"name"`
	Shorthand string `json:"shorthand,omitempty"`
	Type      string `json:"type"`
	Default   string `json:"default"`
	Usage     string `json:"usage"`
}

// helpJSON is cmd and every command under it that --help lists, with the flags each takes
// itself; the global flags are those of the root.
func helpJSON(cmd *cobra.Command) map[string]any {
	return map[string]any{"command": describe(cmd)}
}

func describe(cmd *cobra.Command) commandJSON {
	cmd.InitDefaultHelpFlag()
	c := commandJSON{
		Path: commandPath(cmd), Short: cmd.Short, Usage: cmd.UseLine(), Group: cmd.GroupID,
		Aliases: append([]string{}, cmd.Aliases...), Examples: []string{}, Flags: []flagJSON{}, Commands: []commandJSON{},
	}
	for _, line := range strings.Split(cmd.Example, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			c.Examples = append(c.Examples, line)
		}
	}
	flags := cmd.LocalFlags()
	if !cmd.HasParent() {
		flags = cmd.Flags()
	}
	flags.VisitAll(func(f *pflag.Flag) {
		if f.Hidden || f.Name == "help" && cmd.HasParent() {
			return
		}
		_, usage := pflag.UnquoteUsage(f) // the usage without the backquotes that name its value
		c.Flags = append(c.Flags, flagJSON{Name: f.Name, Shorthand: f.Shorthand, Type: f.Value.Type(), Default: f.DefValue, Usage: usage})
	})
	for _, sub := range cmd.Commands() {
		if sub.IsAvailableCommand() || sub.Name() == "help" {
			c.Commands = append(c.Commands, describe(sub))
		}
	}
	return c
}

// renderHelp prints every --help in one layout: description, Usage, Arguments, Examples,
// Commands, the command's own Flags, the Global flags every command takes, and a link to the
// docs of this release (ADR 0042). It writes through the Printer,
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

	if args := argumentHelp[commandPath(cmd)]; len(args) > 0 {
		section(&b, msg.Text("help.arguments", nil))
		width := 0
		for _, arg := range args {
			width = max(width, len(arg.name))
		}
		for _, arg := range args {
			fmt.Fprintf(&b, "  %-*s  %s\n", width, arg.name, arg.text)
		}
	}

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

	// The command's own flags first; the ones every command takes (--color, --no-color, -h)
	// apart, so they do not crowd out the few that matter here, as gh does.
	if local := cmd.LocalFlags(); local.HasAvailableFlags() {
		section(&b, msg.Text("help.flags", nil))
		b.WriteString(local.FlagUsages())
	}
	if global := cmd.InheritedFlags(); global.HasAvailableFlags() {
		section(&b, msg.Text("help.global_flags", nil))
		b.WriteString(global.FlagUsages())
	}

	// One folder for every command: a link to the command's own page would pass 80 columns.
	b.WriteString("\n" + msg.Text("help.docs", map[string]string{"url": docsURL(Version())}) + "\n")

	p.Help(b.String())
}

// docsURL is the reference folder of the docs for version: the release's tag, so the page
// matches the binary, or main for a build that is not a release.
func docsURL(version string) string {
	ref := "main"
	if releaseVersion.MatchString(version) {
		ref = "v" + version
	}
	return msg.Text("help.docs_url", map[string]string{"ref": ref})
}

// releaseVersion is the version of a tagged release, such as 1.2.0 or 0.1.0-rc.3; a build
// from a commit carries more after it.
var releaseVersion = regexp.MustCompile(`^\d+\.\d+\.\d+(-rc\.\d+)?$`)

// argumentHelp describes the arguments of each command that takes some, in the order of
// its usage line. A test holds every argument of a usage line to an entry.
var argumentHelp = map[string][]struct{ name, text string }{
	"account add": {
		{"<agent>", msg.Text("help.arg.agent", nil)},
		{"<name>", msg.Text("help.arg.new_account", nil)},
	},
	"account adopt":  {{"<name>", msg.Text("help.arg.account", nil)}},
	"account login":  {{"<name>", msg.Text("help.arg.account", nil)}},
	"account token":  {{"<name>", msg.Text("help.arg.account", nil)}},
	"account logout": {{"<name>", msg.Text("help.arg.account", nil)}},
	"account show":   {{"<name>", msg.Text("help.arg.account", nil)}},
	"account remove": {{"<name>", msg.Text("help.arg.account", nil)}},
	"account purge":  {{"<name>", msg.Text("help.arg.removed_account", nil)}},
	"completion":     {{"<shell>", msg.Text("help.arg.shell", nil)}},
	"help":           {{"[command]", msg.Text("help.arg.command", nil)}},
	"start":          {{"[name]", msg.Text("help.arg.session_name", nil)}},
	"run": {
		{"<agent>", msg.Text("help.arg.agent", nil)},
		{"args...", msg.Text("help.arg.agent_args", nil)},
	},
	"use":              {{"[account]", msg.Text("help.arg.pool_account", nil)}},
	"which":            {{"<agent>", msg.Text("help.arg.agent", nil)}},
	"workspace add":    {{"<name>", msg.Text("help.arg.new_workspace", nil)}},
	"workspace show":   {{"<name>", msg.Text("help.arg.workspace", nil)}},
	"workspace remove": {{"<name>", msg.Text("help.arg.workspace", nil)}},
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
