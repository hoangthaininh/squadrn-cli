package cli

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

// completionShells are the shells sqd completion writes a script for.
var completionShells = []string{"bash", "zsh", "fish"}

// newCompletionCmd prints cobra's completion script for a shell. The script calls the hidden
// __complete command of cobra, which answers from the command tree and its flags.
func (a *app) newCompletionCmd() *cobra.Command {
	return &cobra.Command{
		Use:       "completion <shell>",
		Short:     msg.Text("help.completion.short", nil),
		Example:   msg.Text("help.completion.examples", nil),
		Args:      shellArg,
		ValidArgs: completionShells,
		RunE: func(cmd *cobra.Command, args []string) error {
			var b strings.Builder
			var err error
			root := cmd.Root()
			switch args[0] {
			case "bash":
				err = root.GenBashCompletionV2(&b, true)
			case "zsh":
				err = root.GenZshCompletion(&b)
			case "fish":
				err = root.GenFishCompletion(&b, true)
			}
			if err != nil {
				return err
			}
			a.printer().Help(alsoForLongName(args[0], b.String(), root.Name()))
			return nil
		},
	}
}

// shellArg takes one shell name of completionShells.
func shellArg(cmd *cobra.Command, args []string) error {
	if err := oneArg(cmd, args, msg.Text("usage.missing_shell", nil), msg.Text("usage.why_shell", nil)); err != nil {
		return err
	}
	for _, s := range completionShells {
		if args[0] == s {
			return nil
		}
	}
	detail := msg.Text("usage.unknown_shell", map[string]string{"name": args[0]})
	if s := nearest(args[0], completionShells); s != "" {
		return suggest(cmd, detail, args[0], s)
	}
	return usageWhy(cmd, detail, msg.Text("usage.why_shell", nil))
}

// longName is the name of the binary that sqd links to; the script completes it too.
const longName = "squadrn"

// alsoForLongName makes cobra's script for name register longName as well: the script asks
// the program it was called as, so squadrn __complete answers for squadrn.
func alsoForLongName(shell, script, name string) string {
	switch shell {
	case "bash":
		return strings.ReplaceAll(script, " -F __start_"+name+" "+name+"\n", " -F __start_"+name+" "+name+" "+longName+"\n")
	case "zsh":
		script = strings.Replace(script, "#compdef "+name+"\n", "#compdef "+name+" "+longName+"\n", 1)
		return strings.Replace(script, "compdef _"+name+" "+name+"\n", "compdef _"+name+" "+name+" "+longName+"\n", 1)
	case "fish":
		return script + "complete -c " + longName + " --wraps " + name + "\n"
	}
	return script
}
