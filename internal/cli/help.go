package cli

import "github.com/spf13/cobra"

// newHelpCmd replaces cobra's help command, which prints the root help and exits 0 for an
// unknown topic; here an unknown topic is a usage error, like an unknown command.
func newHelpCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "help [command]",
		Short: "Help about any command",
		RunE: func(cmd *cobra.Command, args []string) error {
			target, rest, err := cmd.Root().Find(args)
			if err != nil {
				return usageError{err}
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
