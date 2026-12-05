package cli

import (
	"github.com/spf13/cobra"

	"github.com/hoangthaininh/squadrn-cli/internal/shim"
)

// newInternalCmd holds commands that squadrn writes into agent settings, not for people.
func (a *app) newInternalCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "internal", Hidden: true, Args: unknownCommand}
	cmd.AddCommand(&cobra.Command{
		Use:                "launch",
		Hidden:             true,
		DisableFlagParsing: true, // the command line belongs to Claude Code, flags included
		RunE: func(_ *cobra.Command, args []string) error {
			if code := shim.Launch(args); code != 0 {
				return exitCode(code)
			}
			return nil
		},
	})
	return cmd
}
