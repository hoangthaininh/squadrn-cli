package cli

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hoangthaininh/squadrn-cli/internal/hook"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/shim"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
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
	cmd.AddCommand(a.newRenderPluginCmd())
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

// newRenderPluginCmd writes the core plugin, hooks.json rendered for this binary, into a
// folder: make eval runs claude plugin eval on it (spec "Đánh giá cấu hình agent").
func (a *app) newRenderPluginCmd() *cobra.Command {
	var out string
	cmd := &cobra.Command{
		Use:    "render-plugin --out <dir>",
		Hidden: true,
		Args:   cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if out == "" {
				return usage(c, msg.Text("usage.render_out_missing", nil), "")
			}
			self, err := os.Executable()
			if err != nil {
				return state.IOError(msg.Text("io.read", nil), "squadrn", err)
			}
			binary := shim.HookBinary(self, a.getenv("PATH"))
			if !filepath.IsAbs(binary) {
				return state.IOError(msg.Text("io.read", nil), binary, fs.ErrNotExist)
			}
			files, err := shim.PluginFiles(binary)
			if err != nil {
				return msg.New("internal.unexpected", map[string]string{"summary": err.Error()})
			}
			for name, data := range files {
				path := filepath.Join(out, filepath.FromSlash(name))
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil { //nolint:gosec // a folder the developer named, read by claude plugin eval
					return state.IOError(msg.Text("io.write", nil), path, err)
				}
				if err := os.WriteFile(path, data, 0o644); err != nil { //nolint:gosec // plugin files, not secrets
					return state.IOError(msg.Text("io.write", nil), path, err)
				}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&out, "out", "", msg.Text("help.flag.out", nil))
	return cmd
}
