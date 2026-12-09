package cli

import (
	"io"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// maxStatusInput bounds what is read of the session JSON Claude Code writes on stdin.
const maxStatusInput = 1 << 20

func (a *app) newStatuslineCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "statusline",
		Hidden:  true, // run by Claude Code's statusLine setting, not by people
		Short:   msg.Text("help.statusline.short", nil),
		Example: msg.Text("help.statusline.examples", nil),
		Args:    unknownCommand,
		RunE: func(*cobra.Command, []string) error {
			a.runStatusline()
			return nil
		},
	}
}

// runStatusline prints "workspace (account)" for the Claude Code status line, from the
// variables the shim set for the session, or nothing. It always succeeds: Claude Code hides
// the line of a command that fails. The session JSON on stdin is read and dropped, so Claude
// Code never blocks writing it.
func (a *app) runStatusline() {
	if a.stdin != nil && !term.IsTerminal(int(a.stdin.Fd())) {
		_, _ = io.Copy(io.Discard, io.LimitReader(a.stdin, maxStatusInput))
	}
	ws := a.getenv("SQUADRN_WORKSPACE")
	home, err := xdg.Home(a.getenv)
	if ws == "" || err != nil {
		return
	}
	account, ok := agent.AccountNamed(xdg.DirsFor(home, a.getenv), a.getenv("CLAUDE_CONFIG_DIR"))
	if !ok {
		return
	}
	a.printer().Help(msg.Text("statusline.line", map[string]string{"workspace": ws, "account": account}) + "\n")
}
