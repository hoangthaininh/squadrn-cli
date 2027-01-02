package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/session"
	"github.com/hoangthaininh/squadrn-cli/internal/shim"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
	ratelimit "github.com/hoangthaininh/squadrn-cli/internal/usage"
	"github.com/hoangthaininh/squadrn-cli/internal/workspace"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// startOptions are the answers sqd start has before it asks.
type startOptions struct {
	account    string
	noWorktree bool
}

// newStartCmd is sqd start: a Claude Code session of this workspace with a name that says what
// it works on, in a worktree of its own (ADR 0083).
func (a *app) newStartCmd() *cobra.Command {
	var o startOptions
	cmd := &cobra.Command{
		Use:     "start [name]",
		Short:   msg.Text("help.start.short", nil),
		Example: msg.Text("help.start.examples", nil),
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 1 {
				return usageWhy(cmd, msg.Text("usage.unexpected_argument", map[string]string{"name": args[1]}), msg.Text("usage.why_argument", nil))
			}
			if len(args) == 1 && !profile.ValidName(args[0]) {
				return usageWhy(cmd, msg.Text("usage.invalid_name", map[string]string{"name": args[0]}), msg.Text("usage.why_name", nil))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			r, err := a.startRequest(cmd, strings.Join(args, ""), o)
			if err != nil {
				return err
			}
			return shim.Exec(r)
		},
	}
	cmd.Flags().StringVar(&o.account, "account", "", msg.Text("help.flag.start_account", nil))
	cmd.Flags().BoolVar(&o.noWorktree, "no-worktree", false, msg.Text("help.flag.no_worktree", nil))
	return cmd
}

// startRequest is the session sqd start opens, after the questions for what is not given: the
// name, and the account when the workspace has several.
func (a *app) startRequest(cmd *cobra.Command, name string, o startOptions) (shim.Request, error) {
	none := shim.Request{}
	m, ws, err := a.here()
	if err != nil {
		return none, err
	}
	inUse, ok := m.Account(ws, profile.AgentClaude)
	if !ok {
		return none, msg.New("workspace.agent_not_allowed", map[string]string{"agent": string(profile.AgentClaude), "workspace": ws.Name})
	}
	pool := ws.Pool(profile.AgentClaude)
	if o.account != "" && !slices.Contains(pool, o.account) {
		return none, notInPool(cmd, m, ws, o.account, profile.AgentClaude)
	}
	now := time.Now()
	open, err := openSessions(m.Dirs.State, ws.Name, now)
	if err != nil {
		return none, err
	}
	p := a.printer()
	if name == "" {
		if !p.Interactive() {
			return none, usageWhy(cmd, msg.Text("usage.missing_session_name", nil), msg.Text("usage.why_session_name", nil))
		}
		if name, err = a.askSessionName(open); err != nil {
			return none, err
		}
	}
	if i := slices.IndexFunc(open, func(s session.Session) bool { return s.Name == name }); i >= 0 {
		return none, msg.New("session.name_open", map[string]string{"name": name, "account": open[i].Account, "dir": xdg.Abbreviate(open[i].Cwd, a.getenv("HOME"))})
	}
	account := o.account
	if account == "" {
		account = inUse.Name
		if len(pool) > 1 && p.Interactive() {
			if account, err = a.askStartAccount(m, pool, inUse.Name, open, now); err != nil {
				return none, err
			}
		}
	}
	args := []string{"--name", name}
	if cwd, err := os.Getwd(); err == nil && !o.noWorktree && inRepository(cwd) {
		args = append(args, "--worktree", name)
	}
	if !ws.Agent.CrossSession && state.FirstTime(m.Dirs.State, "start-"+ws.Name) {
		p.Line(msg.Text("start.alone", map[string]string{"workspace": ws.Name}))
	}
	r := a.request(string(profile.AgentClaude), args)
	r.Explicit, r.Account = true, account
	return r, nil
}

// askSessionName asks what the session is for until the answer is a valid name no open session
// has.
func (a *app) askSessionName(open []session.Session) (string, error) {
	for {
		name, err := a.askName(msg.Text("start.ask_name", nil), "")
		if err != nil {
			return "", err
		}
		if !slices.ContainsFunc(open, func(s session.Session) bool { return s.Name == name }) {
			return name, nil
		}
		a.printer().WarnLine(msg.Text("start.name_taken", map[string]string{"name": name}))
	}
}

// askStartAccount asks which account of the pool the session runs on, under a table of them with
// what is used of each. Enter takes the one suggestAccount names.
func (a *app) askStartAccount(m workspace.Machine, pool []string, inUse string, open []session.Session, now time.Time) (string, error) {
	busy := map[string]bool{}
	for _, s := range open {
		busy[s.Account] = true
	}
	store := ratelimit.NewStore(m.Dirs.State)
	readings := map[string]ratelimit.Reading{}
	none := msg.Text("field.none", nil)
	table := make([][]string, 0, len(pool))
	for _, name := range pool {
		five, seven := none, none
		var notes []string
		if name == inUse {
			notes = append(notes, msg.Text("use.state.in_use", nil))
		}
		if busy[name] {
			notes = append(notes, msg.Text("start.account_busy", nil))
		}
		if r, ok, err := store.Load(name); err == nil && ok { // usage nobody can read stops no session
			readings[name] = r
			five, seven = windowCell(r.FiveHour, now, none), windowCell(r.SevenDay, now, none)
			if limit, limited := limitCell(r, now); limited {
				notes = append(notes, limit)
			}
		}
		table = append(table, []string{name, five, seven, orNone(strings.Join(notes, ", "), none)})
	}
	suggested := suggestAccount(pool, inUse, busy, func(name string) (ratelimit.Reading, bool) {
		r, ok := readings[name]
		return r, ok
	}, now)
	p := a.printer()
	p.Table([]string{
		msg.Text("field.account_upper", nil), msg.Text("field.five_hour", nil),
		msg.Text("field.seven_day", nil), msg.Text("field.use_state", nil),
	}, table)
	for {
		answer, err := p.Ask(msg.Text("start.ask_account", map[string]string{"name": suggested}))
		if err != nil {
			return "", err
		}
		if answer == "" {
			return suggested, nil
		}
		if slices.Contains(pool, answer) {
			return answer, nil
		}
		p.WarnLine(msg.Text("usage.unknown_account", map[string]string{"name": answer}))
	}
}

// suggestAccount is the account of pool a new session should run on: the one in use while it is
// free and has room, else the first free one with room in the order of Rank. With none free, a
// second session on the one in use is better than one without room. An account no reading is known
// of counts as one with room.
func suggestAccount(pool []string, inUse string, busy map[string]bool, reading func(string) (ratelimit.Reading, bool), now time.Time) string {
	ranked := ratelimit.Rank(pool, reading, now)
	room := map[string]bool{}
	for _, c := range ranked {
		room[c.Account] = c.Score < ratelimit.RoomBelow // 0 when nothing is known
	}
	if room[inUse] && !busy[inUse] {
		return inUse
	}
	for _, c := range ranked {
		if room[c.Account] && !busy[c.Account] {
			return c.Account
		}
	}
	if !room[inUse] && len(ranked) > 0 {
		return ranked[0].Account
	}
	return inUse
}

// openSessions are the Claude Code sessions of workspace ws that are open at now. One that
// exited without saying so, as after a crash, left its record but not its inbox.
func openSessions(stateDir, ws string, now time.Time) ([]session.Session, error) {
	list, err := session.NewStore(stateDir).List()
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(list, func(s session.Session) bool {
		return s.Workspace != ws || s.Agent != string(profile.AgentClaude) || s.State == session.Ended ||
			s.Stale(now, session.FileMtime) || s.Address != "" && !s.Reachable()
	}), nil
}

// inRepository reports whether dir is in a Git repository or a worktree of one. Claude Code
// refuses --worktree anywhere else.
func inRepository(dir string) bool {
	for d := filepath.Clean(dir); ; d = filepath.Dir(d) {
		if _, err := os.Lstat(filepath.Join(d, ".git")); err == nil {
			return true
		}
		if filepath.Dir(d) == d {
			return false
		}
	}
}
