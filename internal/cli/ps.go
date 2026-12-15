package cli

import (
	"cmp"
	"slices"
	"time"

	"github.com/spf13/cobra"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/session"
	ratelimit "github.com/hoangthaininh/squadrn-cli/internal/usage"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

func (a *app) newPsCmd() *cobra.Command {
	var all bool
	cmd := &cobra.Command{
		Use:     "ps",
		Short:   msg.Text("help.ps.short", nil),
		Example: msg.Text("help.ps.examples", nil),
		Args:    unknownCommand,
		RunE: func(*cobra.Command, []string) error {
			return a.runPs(all, time.Now())
		},
	}
	cmd.Flags().BoolVar(&all, "all", false, msg.Text("help.flag.all_sessions", nil))
	a.jsonFlag(cmd)
	return cmd
}

// runPs lists the Claude Code sessions of squadrn accounts that the track-session hook
// recorded, newest first (ADR 0047): those that have not ended, and with all, those that
// ended in the last day too. Nothing is asked of a session; a stale one probably exited
// without saying so.
func (a *app) runPs(all bool, now time.Time) error {
	home, err := xdg.Home(a.getenv)
	if err != nil {
		return msg.New("state.no_home", nil)
	}
	dirs := xdg.DirsFor(home, a.getenv)
	list, err := session.NewStore(dirs.State).List()
	if err != nil {
		return err
	}
	type row struct {
		s     session.Session
		stale bool
	}
	var rows []row
	for _, s := range list {
		stale := s.Stale(now, session.FileMtime)
		if s.State == session.Ended && (!all || now.Sub(s.Updated) >= session.ShownAfterEnd) {
			continue
		}
		rows = append(rows, row{s, stale})
	}
	slices.SortFunc(rows, func(x, y row) int {
		if c := y.s.Updated.Compare(x.s.Updated); c != 0 {
			return c
		}
		return cmp.Compare(x.s.ID, y.s.ID)
	})
	p := a.printer()
	if a.json {
		out := make([]map[string]any, 0, len(rows))
		for _, r := range rows {
			s := r.s
			out = append(out, map[string]any{
				"session_id": s.ID, "agent": s.Agent, "workspace": nullable(s.Workspace), "account": s.Account,
				"cwd": s.Cwd, "transcript_path": nullable(s.Transcript), "state": s.State, "stale": r.stale,
				"started": s.Started.UTC().Format(time.RFC3339), "since": s.Since.UTC().Format(time.RFC3339),
				"updated": s.Updated.UTC().Format(time.RFC3339),
			})
		}
		return p.JSON(a.command, map[string]any{"sessions": out}, nil)
	}
	if len(rows) == 0 {
		p.Line(msg.Text("ps.none", nil))
		return nil
	}
	next := a.nextAccounts(now)
	none := msg.Text("field.none", nil)
	table := make([][]string, 0, len(rows))
	for _, r := range rows {
		s := r.s
		st := string(s.State)
		switch {
		case r.stale:
			st = msg.Text("ps.stale", nil)
		case s.State == session.Limited:
			if account, ok := next(s.Workspace, s.Account); ok {
				st = msg.Text("ps.limited_switch", map[string]string{"account": account})
			}
		}
		table = append(table, []string{orNone(s.Workspace, none), s.Account, p.Path(s.Cwd), st, ago(now.Sub(s.Since))})
	}
	p.Table([]string{
		msg.Text("field.workspace_column", nil), msg.Text("field.account_column", nil), msg.Text("field.folder", nil),
		msg.Text("field.use_state", nil), msg.Text("field.since", nil),
	}, table)
	return nil
}

// nextAccounts returns a function that names the account of a workspace's Claude pool to
// switch to from current, by the rule of ADR 0046; without a profile it names none.
func (a *app) nextAccounts(now time.Time) func(ws, current string) (string, bool) {
	m, err := a.machine()
	if err != nil {
		return func(string, string) (string, bool) { return "", false }
	}
	store := ratelimit.NewStore(m.Dirs.State)
	load := func(name string) (ratelimit.Reading, bool) {
		r, ok, err := store.Load(name)
		return r, ok && err == nil
	}
	return func(wsName, current string) (string, bool) {
		ws, ok := m.Profile.Workspaces[wsName]
		if !ok {
			return "", false
		}
		for _, c := range ratelimit.Rank(ws.Pool(profile.AgentClaude), load, now) {
			if c.Account != current {
				return c.Account, true
			}
		}
		return "", false
	}
}
