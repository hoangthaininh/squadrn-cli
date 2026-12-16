package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/agent/claude"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/shim"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
	ratelimit "github.com/hoangthaininh/squadrn-cli/internal/usage" // the name usage is taken by usage()
	"github.com/hoangthaininh/squadrn-cli/internal/workspace"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

type useOptions struct {
	reset, resume, pick bool
	agent               string
}

// pickLimit is how many of a folder's sessions --pick offers, last written first.
const pickLimit = 10

// newUseCmd is sqd use: the account of the current folder's workspace, picked from its pool
// on this machine only; the profile does not change (ADR 0039).
func (a *app) newUseCmd() *cobra.Command {
	var o useOptions
	cmd := &cobra.Command{
		Use:     "use [account]",
		Short:   msg.Text("help.use.short", nil),
		Example: msg.Text("help.use.examples", nil),
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 1 {
				return usageWhy(cmd, msg.Text("usage.unexpected_argument", map[string]string{"name": args[1]}), msg.Text("usage.why_argument", nil))
			}
			if o.agent != "" {
				if err := checkAgent(cmd, o.agent); err != nil {
					return err
				}
			}
			if o.resume && len(args) == 0 {
				return usageWhy(cmd, msg.Text("usage.continue_needs_account", nil), msg.Text("usage.why_continue", nil))
			}
			if o.pick && !o.resume {
				return usageWhy(cmd, msg.Text("usage.pick_needs_continue", nil), msg.Text("usage.why_pick", nil))
			}
			if o.reset && len(args) == 1 {
				return usageWhy(cmd, msg.Text("usage.unexpected_argument", map[string]string{"name": args[0]}), msg.Text("usage.why_reset", nil))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 1 {
				return a.runUseSwitch(cmd, args[0], o)
			}
			return a.runUse(o)
		},
		ValidArgsFunction: a.completeUse,
	}
	cmd.Flags().BoolVar(&o.reset, "reset", false, msg.Text("help.flag.reset", nil))
	cmd.Flags().StringVar(&o.agent, "agent", "", msg.Text("help.flag.use_agent", nil))
	cmd.Flags().BoolVar(&o.resume, "continue", false, msg.Text("help.flag.continue", nil))
	cmd.Flags().BoolVar(&o.pick, "pick", false, msg.Text("help.flag.pick", nil))
	a.jsonFlag(cmd)
	cmd.MarkFlagsMutuallyExclusive("reset", "continue")
	cmd.MarkFlagsMutuallyExclusive("json", "continue")
	return cmd
}

// here loads the machine and the workspace of the current folder, or workspace.not_found.
func (a *app) here() (workspace.Machine, profile.Workspace, error) {
	m, err := a.machine()
	if err != nil {
		return m, profile.Workspace{}, err
	}
	cwd, _ := os.Getwd()
	ws, ok := m.Resolve(cwd)
	if !ok {
		return m, ws, msg.New("workspace.not_found", map[string]string{"dir": xdg.Abbreviate(cwd, a.getenv("HOME"))})
	}
	return m, ws, nil
}

// useAgents are the agents a command of sqd use acts on: the one --agent names, or both.
func useAgents(o useOptions) []profile.Agent {
	if o.agent != "" {
		return []profile.Agent{profile.Agent(o.agent)}
	}
	return []profile.Agent{profile.AgentClaude, profile.AgentCodex}
}

// runUse lists the pools of the current folder's workspace, or with --reset goes back to the
// defaults.
func (a *app) runUse(o useOptions) error {
	m, ws, err := a.here()
	if err != nil {
		return err
	}
	if o.reset {
		return a.resetUse(m, ws, o)
	}
	p := a.printer()
	readings, err := ratelimit.NewStore(m.Dirs.State).All()
	if err != nil {
		return err
	}
	now := time.Now()
	none := msg.Text("field.none", nil)
	list := []map[string]any{}
	var table [][]string
	for _, ag := range useAgents(o) {
		inUse, _ := m.Account(ws, ag)
		for i, name := range ws.Pool(ag) {
			entry := map[string]any{"agent": ag, "account": name, "in_use": name == inUse.Name, "default": i == 0,
				"five_hour": nil, "seven_day": nil, "limited": false, "limited_until": nil}
			five, seven := none, none
			st := useState(name == inUse.Name, i == 0)
			if r, ok := readings[name]; ok && ag == profile.AgentClaude {
				entry["five_hour"], entry["seven_day"] = windowJSON(r.FiveHour, now), windowJSON(r.SevenDay, now)
				entry["limited"], entry["limited_until"] = limitJSON(r, now)
				five, seven = windowCell(r.FiveHour, now, none), windowCell(r.SevenDay, now, none)
				if limit, limited := limitCell(r, now); limited {
					st = limit
					if name == inUse.Name || i == 0 {
						st = msg.Text("use.state.with_limit", map[string]string{"state": useState(name == inUse.Name, i == 0), "limit": limit})
					}
				}
			}
			list = append(list, entry)
			table = append(table, []string{string(ag), name, five, seven, st})
		}
	}
	if a.json {
		return p.JSON(a.command, map[string]any{"workspace": ws.Name, "accounts": list}, nil)
	}
	p.Line(msg.Text("use.heading", map[string]string{"workspace": ws.Name}))
	p.Table([]string{
		msg.Text("field.agent", nil), msg.Text("field.account_upper", nil), msg.Text("field.five_hour", nil),
		msg.Text("field.seven_day", nil), msg.Text("field.use_state", nil),
	}, table)
	return nil
}

// spareAccount is the account of pool other than current with the lowest 5-hour use at now,
// among those whose reading still counts: fresh, or with its 5-hour window started over.
// Ties go to the earlier name; false when no other account has such a reading.
func spareAccount(pool []string, current string, reading func(string) (ratelimit.Reading, bool), now time.Time) (string, float64, bool) {
	best, bestUsed, found := "", 0.0, false
	for _, name := range pool {
		if name == current {
			continue
		}
		r, ok := reading(name)
		if !ok || r.FiveHour == nil || (!r.Fresh(now) && !r.FiveHour.Reset(now)) {
			continue
		}
		if _, limited := r.Limited(now); limited {
			continue
		}
		used := r.FiveHour.UsedAt(now)
		if !found || used < bestUsed || (used == bestUsed && name < best) {
			best, bestUsed, found = name, used, true
		}
	}
	return best, bestUsed, found
}

// useState says whether an account of a pool is the one in use, the default, or both.
func useState(inUse, dflt bool) string {
	switch {
	case inUse && dflt:
		return msg.Text("use.state.both", nil)
	case inUse:
		return msg.Text("use.state.in_use", nil)
	case dflt:
		return msg.Text("use.state.default", nil)
	}
	return msg.Text("field.none", nil)
}

// changeSelection applies change to the selection of this machine under the state lock, so
// two commands never lose each other's pick.
func changeSelection(m workspace.Machine, change func(state.Selection)) error {
	release, err := state.Lock(m.Dirs.State, lockWait)
	if err != nil {
		return err
	}
	defer release()
	sel, err := state.ReadSelection(m.Dirs.State)
	if err != nil {
		return err
	}
	change(sel)
	return state.WriteSelection(m.Dirs.State, sel)
}

// resetUse forgets the accounts picked for the workspace, so its defaults run again.
func (a *app) resetUse(m workspace.Machine, ws profile.Workspace, o useOptions) error {
	agents := useAgents(o)
	err := changeSelection(m, func(sel state.Selection) {
		for _, ag := range agents {
			delete(sel[ws.Name], string(ag))
		}
	})
	if err != nil {
		return err
	}
	p := a.printer()
	accounts := map[string]any{}
	m.Selection = state.Selection{} // only this workspace is asked about, and its picks are gone
	for _, ag := range agents {
		picked, ok := m.Picked(ws, ag)
		if !ok {
			continue
		}
		accounts[string(ag)] = picked.Account
		if picked.By == workspace.PickedDefault {
			p.Line(msg.Text("use.reset", map[string]string{"workspace": ws.Name, "account": picked.Account, "agent": string(ag)}))
		} else {
			p.Line(msg.Text("use.reset_least_used", map[string]string{"workspace": ws.Name, "account": picked.Account, "agent": string(ag)}))
		}
	}
	if a.json {
		return p.JSON(a.command, map[string]any{"workspace": ws.Name, "accounts": accounts}, nil)
	}
	return nil
}

// runUseSwitch picks name for its agent in the current folder's workspace and, with
// --continue, resumes there the newest session of this folder of the account used before.
func (a *app) runUseSwitch(cmd *cobra.Command, name string, o useOptions) error {
	m, ws, err := a.here()
	if err != nil {
		return err
	}
	acct, known := m.Profile.Accounts[name]
	ag := acct.Agent
	if o.agent != "" {
		ag = profile.Agent(o.agent)
		if known && acct.Agent != ag {
			return usageWhy(cmd, msg.Text("usage.wrong_agent_account", map[string]string{"name": name, "agent": string(acct.Agent)}), msg.Text("usage.why_account", nil))
		}
	}
	if !known || !slices.Contains(ws.Pool(ag), name) {
		return notInPool(cmd, m, ws, name, ag)
	}
	if o.resume && ag == profile.AgentCodex {
		return msg.New("session.resume_unsupported", map[string]string{"agent": string(ag)})
	}
	before, _ := m.Account(ws, ag)
	chosen := ""
	if o.pick {
		// Asked before switching: with nothing to pick, or no terminal to ask in, the
		// account in use stays.
		if chosen, err = a.pickTranscript(cmd, before); err != nil {
			return err
		}
	}
	err = changeSelection(m, func(sel state.Selection) {
		if sel[ws.Name] == nil {
			sel[ws.Name] = map[string]string{}
		}
		sel[ws.Name][string(ag)] = name
	})
	if err != nil {
		return err
	}
	p := a.printer()
	if a.json {
		return p.JSON(a.command, map[string]any{"workspace": ws.Name, "agent": ag, "account": name, "previous": before.Name}, nil)
	}
	p.Line(msg.Text("use.switched", map[string]string{"workspace": ws.Name, "account": name, "agent": string(ag)}))
	if !o.resume {
		return nil
	}
	if chosen != "" {
		return a.resumePath(chosen)
	}
	return a.resume(before)
}

// notInPool refuses an account the workspace's pool for agent does not list, suggesting the
// nearest name in it when the name is not an account of the profile.
func notInPool(cmd *cobra.Command, m workspace.Machine, ws profile.Workspace, name string, ag profile.Agent) error {
	if ag == "" {
		ag = profile.AgentClaude
		if len(ws.Pool(ag)) == 0 {
			ag = profile.AgentCodex
		}
	}
	detail := msg.Text("usage.not_in_pool", map[string]string{"name": name, "agent": string(ag), "workspace": ws.Name})
	var pool []string
	for _, candidate := range []profile.Agent{profile.AgentClaude, profile.AgentCodex} {
		pool = append(pool, ws.Pool(candidate)...)
	}
	// An account of the profile is what was meant, not a typo of another one.
	if _, known := m.Profile.Accounts[name]; !known {
		if s := nearest(name, pool); s != "" {
			return suggest(cmd, detail, name, s)
		}
	}
	return msg.New("usage.invalid", map[string]string{
		"detail":  detail,
		"command": commandPath(cmd),
		"why":     msg.Text("usage.why_not_in_pool", map[string]string{"agent": string(ag), "workspace": ws.Name}),
		"fix":     "sqd profile path",
	})
}

// resume runs claude here on the account now in use with --resume and the newest transcript
// of this folder in the folder of before, the account used until now: Claude Code resumes the
// session stored at that path (Claude Code docs, Sessions, "Resume a session"). The agent
// runs the way sqd run does, through the shim's plan.
func (a *app) resume(before profile.Account) error {
	cwd, _ := os.Getwd()
	home, err := xdg.Home(a.getenv)
	if err != nil {
		return msg.New("state.no_home", nil)
	}
	dir := agent.AccountDir(xdg.DirsFor(home, a.getenv), before)
	project := a.getenv("CLAUDE_CODE_PROJECT_DIR_NAME")
	path, ok, err := claude.NewestTranscript(dir, cwd, project)
	if !ok && err == nil {
		if physical, rerr := filepath.EvalSymlinks(cwd); rerr == nil && physical != cwd {
			path, ok, err = claude.NewestTranscript(dir, physical, project)
		}
	}
	if err != nil {
		return msg.IOError(msg.Text("io.read", nil), filepath.Join(dir, "projects"), err)
	}
	if !ok {
		return msg.New("session.no_transcript", map[string]string{
			"dir": xdg.Abbreviate(cwd, a.getenv("HOME")), "account": before.Name,
		})
	}
	return a.resumePath(path)
}

// resumePath runs claude here on the account now in use with --resume path --fork-session.
// Without --fork-session Claude Code either refuses a session started with another account or
// keeps writing it into the old account's folder; with it, the conversation continues as a
// copy with a new id in the folder of the account now in use, and the old one stays where it
// was (Claude Code docs, Sessions, "Branch a session"; ADR 0053).
func (a *app) resumePath(path string) error {
	a.printer().Line(msg.Text("use.resuming", map[string]string{"path": xdg.Abbreviate(path, a.getenv("HOME"))}))
	r := a.request(string(profile.AgentClaude), []string{"--resume", path, "--fork-session"})
	r.Explicit = true
	return shim.Exec(r)
}

// pickTranscript lists the sessions of this folder in the folder of before, last written
// first, and asks which one to resume; Enter takes the first. Only the file names, times and
// sizes are shown: a transcript's content is never read (ADR 0049).
func (a *app) pickTranscript(cmd *cobra.Command, before profile.Account) (string, error) {
	p := a.printer()
	if !p.Interactive() {
		return "", usageWhy(cmd, msg.Text("usage.pick_no_terminal", nil), msg.Text("usage.why_pick_terminal", nil))
	}
	cwd, _ := os.Getwd()
	home, err := xdg.Home(a.getenv)
	if err != nil {
		return "", msg.New("state.no_home", nil)
	}
	dir := agent.AccountDir(xdg.DirsFor(home, a.getenv), before)
	project := a.getenv("CLAUDE_CODE_PROJECT_DIR_NAME")
	list, err := claude.Transcripts(dir, cwd, project, pickLimit)
	if len(list) == 0 && err == nil {
		if physical, rerr := filepath.EvalSymlinks(cwd); rerr == nil && physical != cwd {
			list, err = claude.Transcripts(dir, physical, project, pickLimit)
		}
	}
	if err != nil {
		return "", msg.IOError(msg.Text("io.read", nil), filepath.Join(dir, "projects"), err)
	}
	if len(list) == 0 {
		return "", msg.New("session.no_transcript", map[string]string{"dir": xdg.Abbreviate(cwd, a.getenv("HOME")), "account": before.Name})
	}
	now := time.Now()
	rows := make([][]string, len(list))
	for i, t := range list {
		rows[i] = []string{strconv.Itoa(i + 1), ago(now.Sub(t.ModTime)), sizeText(t.Size), strings.TrimSuffix(filepath.Base(t.Path), ".jsonl")}
	}
	p.Line(msg.Text("use.pick_heading", map[string]string{"account": before.Name}))
	p.Table([]string{"#", msg.Text("field.written", nil), msg.Text("field.size", nil), msg.Text("field.session", nil)}, rows)
	for {
		answer, err := p.Ask(msg.Text("use.pick_question", map[string]string{"count": strconv.Itoa(len(list))}))
		if err != nil {
			return "", err
		}
		if answer == "" {
			return list[0].Path, nil
		}
		if n, err := strconv.Atoi(answer); err == nil && n >= 1 && n <= len(list) {
			return list[n-1].Path, nil
		}
		p.WarnLine(msg.Text("use.pick_invalid", map[string]string{"answer": answer, "count": strconv.Itoa(len(list))}))
	}
}

// sizeText shows a file size in KB below a megabyte, else in MB with one decimal.
func sizeText(n int64) string {
	if n < 1<<20 {
		return msg.Text("use.size_kb", map[string]string{"size": strconv.FormatInt(max(1, (n+1023)/1024), 10)})
	}
	return msg.Text("use.size_mb", map[string]string{"size": strconv.FormatFloat(float64(n)/(1<<20), 'f', 1, 64)})
}

// completeUse offers the accounts of the current folder's workspace.
func (a *app) completeUse(_ *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	_, ws, err := a.here()
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	return slices.Concat(ws.ClaudePool, ws.CodexPool), cobra.ShellCompDirectiveNoFileComp
}
