package cli

import (
	"io"
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/config"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	ratelimit "github.com/hoangthaininh/squadrn-cli/internal/usage" // the name usage is taken by usage()
	"github.com/hoangthaininh/squadrn-cli/internal/workspace"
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
			a.runStatusline(time.Now())
			return nil
		},
	}
}

// runStatusline prints "workspace (account)" for the Claude Code status line, from the
// variables the shim set for the session, followed by the account's rate-limit windows when
// the session JSON on stdin holds them; it records them for sqd usage (ADR 0039). It always
// succeeds and prints nothing on any problem: Claude Code hides the line of a command that
// fails.
func (a *app) runStatusline(now time.Time) {
	input := a.statusInput()
	home, dirs, err := xdg.Session(a.getenv)
	if err != nil {
		return
	}
	account, ok := workspace.SessionHomes(dirs, home).Named(profile.AgentClaude, a.getenv("CLAUDE_CONFIG_DIR"))
	if !ok {
		return
	}
	reading, seen := ratelimit.FromStatusLine(input, account, now)
	if seen {
		_, _ = ratelimit.NewStore(dirs.State).Record(reading) // a cache: the line matters more
	}
	ws := a.getenv("SQUADRN_WORKSPACE")
	if ws == "" {
		return
	}
	warn := config.DefaultUsageWarn
	if cfg, err := config.Load(filepath.Join(dirs.Config, config.FileName), home); err == nil {
		warn = cfg.UsageWarn
	}
	p := a.printer()
	parts := []string{msg.Text("statusline.line", map[string]string{"workspace": ws, "account": account})}
	if part, ok := a.tokenPart(dirs, home, account, now); ok {
		parts = append(parts, part)
	}
	if seen {
		parts = append(parts, windowParts(reading, warn, now, p.Alert)...)
		if stored, ok, err := ratelimit.NewStore(dirs.State).Load(account); err == nil && ok {
			if text, limited := limitCell(stored, now); limited {
				parts = append(parts, p.Alert(text))
			}
		}
		if atWarn(reading, warn, now) {
			if part, ok := a.switchSuggestion(dirs, home, ws, account, now); ok {
				parts = append(parts, part)
			}
		}
	}
	p.Help(strings.Join(parts, " "+msg.Text("statusline.separator", nil)+" ") + "\n")
}

// statusInput is the session JSON on stdin, or nil when stdin is a terminal or the input is
// larger than maxStatusInput. Reading it also keeps Claude Code from blocking on the write.
func (a *app) statusInput() []byte {
	if a.stdin == nil || term.IsTerminal(int(a.stdin.Fd())) {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(a.stdin, maxStatusInput+1))
	if err != nil || len(data) > maxStatusInput {
		return nil
	}
	return data
}

// windowParts are the status line parts of a reading, 5-hour window first: "5h 87% ↻14:30"
// and "7d 41%", each marked by alert when at or above warn percent. A part that is absent
// is left out.
func windowParts(r ratelimit.Reading, warn int, now time.Time, alert func(string) string) []string {
	var parts []string
	mark := func(text string, used float64) string {
		if used >= float64(warn) {
			return alert(msg.Text("statusline.warn", map[string]string{"window": text}))
		}
		return text
	}
	if w := r.FiveHour; w != nil {
		used := w.UsedAt(now)
		name := msg.Text("statusline.five_hour", nil)
		text := msg.Text("statusline.window", map[string]string{"window": name, "percent": percent(used)})
		if !w.ResetsAt.IsZero() && !w.Reset(now) {
			text = msg.Text("statusline.window_reset", map[string]string{
				"window": name, "percent": percent(used), "time": w.ResetsAt.Local().Format("15:04"),
			})
		}
		parts = append(parts, mark(text, used))
	}
	if w := r.SevenDay; w != nil {
		used := w.UsedAt(now)
		text := msg.Text("statusline.window", map[string]string{"window": msg.Text("statusline.seven_day", nil), "percent": percent(used)})
		parts = append(parts, mark(text, used))
	}
	return parts
}

// atWarn reports whether a window of r is at or above warn percent at now.
func atWarn(r ratelimit.Reading, warn int, now time.Time) bool {
	for _, w := range []*ratelimit.Window{r.FiveHour, r.SevenDay} {
		if w != nil && w.UsedAt(now) >= float64(warn) {
			return true
		}
	}
	return false
}

// switchSuggestion is the status line part that suggests another account of the session's
// workspace pool, one known to have room, with the percent used of its fuller window
// (ADR 0063). The workspace is read from the approved snapshot; any problem means no
// suggestion, never a failing status line.
func (a *app) switchSuggestion(dirs xdg.Dirs, home, wsName, current string, now time.Time) (string, bool) {
	m, err := workspace.Load(dirs, home, a.getenv, Version())
	if err != nil {
		return "", false
	}
	ws, ok := m.Profile.Workspaces[wsName]
	if !ok {
		return "", false
	}
	store := ratelimit.NewStore(dirs.State)
	spare, ok := ratelimit.Spare(ws.Pool(profile.AgentClaude), current, func(name string) (ratelimit.Reading, bool) {
		r, ok, err := store.Load(name)
		return r, ok && err == nil
	}, now)
	if !ok {
		return "", false
	}
	return msg.Text("statusline.suggest", map[string]string{"account": spare.Account, "percent": percent(spare.Score)}), true
}

// tokenShownWithin is how long before its last day the status line names a token; doctor and
// sqd use start earlier.
const tokenShownWithin = 7 * 24 * time.Hour

// tokenPart is the status line part about the token of the session's account once it ended or
// ends within days: Claude Code itself then says to run /login, which helps only that one
// session (ADR 0078).
func (a *app) tokenPart(dirs xdg.Dirs, home, account string, now time.Time) (string, bool) {
	m, err := workspace.Load(dirs, home, a.getenv, Version())
	if err != nil {
		return "", false
	}
	acct := m.Profile.Accounts[account]
	e := agent.TokenProblem(acct, now)
	switch {
	case e == nil:
		return "", false
	case e.Code == "auth.token_ended":
		return a.printer().Alert(msg.Text("statusline.token_ended", map[string]string{"account": account})), true
	case acct.TokenEnd().Sub(now) >= tokenShownWithin:
		return "", false
	}
	return a.printer().Alert(msg.Text("statusline.token_ends", map[string]string{"account": account, "date": acct.SecretExpires})), true
}

// percent shows a used percentage as a whole number, rounded down so a window shows 100%
// only when it is full.
func percent(used float64) string {
	return strconv.Itoa(int(math.Floor(used)))
}
