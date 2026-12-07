package cli

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/hoangthaininh/squadrn-cli/internal/hook"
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
	cmd.AddCommand(&cobra.Command{
		Use:                "hook <name>",
		Hidden:             true,
		DisableFlagParsing: true,
		// A wrong call is an unknown hook, which blocks: a usage error would exit 1, and
		// Claude Code lets the event through on 1.
		RunE: func(c *cobra.Command, args []string) error {
			code := hook.Main(c.Context(), strings.Join(args, " "), a.stdin, a.stdout, a.stderr, a.getenv)
			if code != 0 {
				return exitCode(code)
			}
			return nil
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use:    "secret-resolve <account>",
		Hidden: true,
		Args:   accountArg,
		RunE: func(c *cobra.Command, args []string) error {
			return a.runSecretResolve(c, args[0])
		},
	})
	return cmd
}
