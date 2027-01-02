package cli

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/session"
	ratelimit "github.com/hoangthaininh/squadrn-cli/internal/usage"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

func (a *app) newPsCmd() *cobra.Command {
	var all, peers bool
	cmd := &cobra.Command{
		Use:     "ps",
		Short:   msg.Text("help.ps.short", nil),
		Example: msg.Text("help.ps.examples", nil),
		Args:    unknownCommand,
		RunE: func(*cobra.Command, []string) error {
			if peers {
				return a.runPeers(time.Now())
			}
			return a.runPs(all, time.Now())
		},
	}
	cmd.Flags().BoolVar(&all, "all", false, msg.Text("help.flag.all_sessions", nil))
	cmd.Flags().BoolVar(&peers, "peers", false, msg.Text("help.flag.peers", nil))
	cmd.MarkFlagsMutuallyExclusive("all", "peers")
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
	var rows []psRow
	for _, s := range list {
		stale := s.Stale(now, session.FileMtime)
		if s.State == session.Ended && (!all || now.Sub(s.Updated) >= session.ShownAfterEnd) {
			continue
		}
		rows = append(rows, psRow{s, stale})
	}
	slices.SortFunc(rows, newestFirst)
	p := a.printer()
	if a.json {
		address := func(psRow) string { return "" }
		if m, err := a.machine(); err == nil {
			address = addresses(m.Profile, list)
		}
		return a.psJSON(rows, address)
	}
	if len(rows) == 0 {
		p.Line(msg.Text("ps.none", nil))
		return nil
	}
	next := a.nextAccounts(now)
	none := msg.Text("field.none", nil)
	named := slices.ContainsFunc(rows, func(r psRow) bool { return r.s.Name != "" })
	header := []string{
		msg.Text("field.workspace_column", nil), msg.Text("field.account_column", nil), msg.Text("field.folder", nil),
		msg.Text("field.use_state", nil), msg.Text("field.since", nil),
	}
	gated := slices.ContainsFunc(rows, func(r psRow) bool { return r.s.GateResult() != "" })
	if gated {
		header = append(header, msg.Text("field.gate", nil))
	}
	if named {
		header = slices.Insert(header, 0, msg.Text("field.name", nil))
	}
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
		line := []string{orNone(s.Workspace, none), s.Account, p.Path(s.Cwd), st, ago(now.Sub(s.Since))}
		if gated {
			line = append(line, strings.ReplaceAll(orNone(s.GateResult(), none), "_", " "))
		}
		if named {
			line = slices.Insert(line, 0, orNone(s.Name, none))
		}
		table = append(table, line)
	}
	p.Table(header, table)
	return nil
}

// psRow is a listed session.
type psRow struct {
	s     session.Session
	stale bool
}

func newestFirst(x, y psRow) int {
	if c := y.s.Updated.Compare(x.s.Updated); c != 0 {
		return c
	}
	return cmp.Compare(x.s.ID, y.s.ID)
}

func (a *app) psJSON(rows []psRow, address func(psRow) string) error {
	out := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		s := r.s
		out = append(out, map[string]any{
			"session_id": s.ID, "agent": s.Agent, "workspace": nullable(s.Workspace), "account": s.Account,
			"name": nullable(s.Name), "address": nullable(address(r)),
			"cwd": s.Cwd, "transcript_path": nullable(s.Transcript), "state": s.State, "stale": r.stale, "gate": nullable(s.GateResult()),
			"started": s.Started.UTC().Format(time.RFC3339), "since": s.Since.UTC().Format(time.RFC3339),
			"updated": s.Updated.UTC().Format(time.RFC3339),
		})
	}
	return a.printer().JSON(a.command, map[string]any{"sessions": out}, nil)
}

// runPeers lists the sessions Claude can message from the current folder: those of its workspace
// on any account, but for the one that asks. ListAgents of Claude Code lists only the sessions of
// one account (ADR 0082).
func (a *app) runPeers(now time.Time) error {
	m, ws, err := a.here()
	if err != nil {
		return err
	}
	list, err := session.NewStore(m.Dirs.State).List()
	if err != nil {
		return err
	}
	address := addresses(m.Profile, list)
	self := session.Address(a.getenv("CLAUDE_CODE_MESSAGING_SOCKET"))
	var rows []psRow
	for _, s := range list {
		r := psRow{s, s.Stale(now, session.FileMtime)}
		if to := address(r); s.Workspace == ws.Name && to != "" && to != self {
			rows = append(rows, r)
		}
	}
	slices.SortFunc(rows, newestFirst)
	p := a.printer()
	switch {
	case a.json:
		return a.psJSON(rows, address)
	case !ws.Agent.CrossSession:
		p.Line(msg.Text("ps.peers_off", map[string]string{"workspace": ws.Name}))
		return nil
	case len(rows) == 0:
		p.Line(msg.Text("ps.peers_none", map[string]string{"workspace": ws.Name}))
		if ws.Default(profile.AgentClaude) != "" {
			p.Next("sqd start <name>")
		}
		return nil
	}
	none := msg.Text("field.none", nil)
	table := make([][]string, 0, len(rows))
	for _, r := range rows {
		table = append(table, []string{orNone(r.s.Name, none), r.s.Account, p.Path(r.s.Cwd), string(r.s.State), r.s.Address})
	}
	p.Table([]string{
		msg.Text("field.name", nil), msg.Text("field.account_column", nil), msg.Text("field.folder", nil),
		msg.Text("field.use_state", nil), msg.Text("field.address", nil),
	}, table)
	return nil
}

// addresses returns a function that tells where to message a session, or "" when it takes no
// messages: it is open and its workspace has cross_session. Of two records with one socket, as
// after a crash, the newer has it.
func addresses(prof *profile.Profile, list []session.Session) func(psRow) string {
	owner := map[string]session.Session{}
	for _, s := range list {
		if o, ok := owner[s.Address]; s.State != session.Ended && (!ok || newestFirst(psRow{s: s}, psRow{s: o}) < 0) {
			owner[s.Address] = s
		}
	}
	return func(r psRow) string {
		s := r.s
		if s.Agent != string(profile.AgentClaude) || s.State == session.Ended || r.stale || owner[s.Address].ID != s.ID ||
			!prof.Workspaces[s.Workspace].Agent.CrossSession || !s.Reachable() {
			return ""
		}
		return s.Address
	}
}

// nextAccounts returns a function that names the account of a workspace's Claude pool to
// switch to from current, by the rule of ADR 0063; without a profile it names none.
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
		c, ok := ratelimit.Next(ws.Pool(profile.AgentClaude), current, load, now)
		return c.Account, ok
	}
}
