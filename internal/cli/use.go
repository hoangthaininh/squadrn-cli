package cli

import (
	"context"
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
	reset, resume, pick, next bool
	agent                     string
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
					return inFlag(err, "--agent")
				}
			}
			if o.next && len(args) == 1 {
				return usageWhy(cmd, msg.Text("usage.unexpected_argument", map[string]string{"name": args[0]}), msg.Text("usage.why_next", nil))
			}
			if o.next && o.agent != "" && o.agent != string(profile.AgentClaude) {
				return usageWhy(cmd, msg.Text("usage.next_claude_only", nil), msg.Text("usage.why_next_claude_only", nil))
			}
			if o.resume && len(args) == 0 && !o.next {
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
			if o.next {
				return a.runUseNext(cmd, o)
			}
			if len(args) == 1 {
				return a.runUseSwitch(cmd, args[0], o)
			}
			return a.runUse(cmd.Context(), o)
		},
		ValidArgsFunction: a.completeUse,
	}
	cmd.Flags().BoolVar(&o.reset, "reset", false, msg.Text("help.flag.reset", nil))
	cmd.Flags().StringVar(&o.agent, "agent", "", msg.Text("help.flag.use_agent", nil))
	cmd.Flags().BoolVar(&o.resume, "continue", false, msg.Text("help.flag.continue", nil))
	cmd.Flags().BoolVar(&o.pick, "pick", false, msg.Text("help.flag.pick", nil))
	cmd.Flags().BoolVar(&o.next, "next", false, msg.Text("help.flag.next", nil))
	a.jsonFlag(cmd)
	cmd.MarkFlagsMutuallyExclusive("reset", "continue")
	cmd.MarkFlagsMutuallyExclusive("reset", "next")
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
	if cwd == "" {
		cwd = a.getenv("PWD") // a deleted folder has no other name
	}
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
	return profile.Agents()
}

// runUse lists the pools of the current folder's workspace, or with --reset goes back to the
// defaults.
func (a *app) runUse(ctx context.Context, o useOptions) error {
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
	if len(table) == 0 { // --agent names one the workspace does not allow
		p.Line(msg.Text("use.not_allowed", map[string]string{"workspace": ws.Name, "agent": o.agent}))
		return nil
	}
	p.Line(msg.Text("use.heading", map[string]string{"workspace": ws.Name}))
	p.Table([]string{
		msg.Text("field.agent", nil), msg.Text("field.account_upper", nil), msg.Text("field.five_hour", nil),
		msg.Text("field.seven_day", nil), msg.Text("field.use_state", nil),
	}, table)
	for _, ag := range useAgents(o) {
		if inUse, ok := m.Account(ws, ag); ok {
			a.warnInSession(m, ws, ag, inUse.Name)
		}
		a.warnTokens(ctx, m, ws.Pool(ag))
	}
	return nil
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

// warnInSession says, in a shell opened from a session, that an agent started there keeps the
// account of that session: the shim picks once per chain of programs (ADR 0018). account is the
// one a new terminal gets.
func (a *app) warnInSession(m workspace.Machine, ws profile.Workspace, ag profile.Agent, account any) {
	name, _ := account.(string)
	inherited := a.getenv(agent.AccountVar(ag))
	if name == "" || inherited == "" || a.getenv("SQUADRN_SHIM_DEPTH") == "" || a.getenv("SQUADRN_WORKSPACE") != ws.Name ||
		filepath.Clean(inherited) == agent.AccountDir(m.Dirs, profile.Account{Name: name, Agent: ag}) {
		return
	}
	a.printer().WarnLine(msg.Text("use.in_session", map[string]string{"agent": string(ag), "account": name}))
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
	if len(accounts) == 0 {
		p.Line(msg.Text("use.not_allowed", map[string]string{"workspace": ws.Name, "agent": o.agent}))
	}
	for _, ag := range agents {
		a.warnInSession(m, ws, ag, accounts[string(ag)])
	}
	return nil
}

// runUseNext switches to the best Claude account left in the pool, the one a limit
// notification names (ADR 0063): another one than the account in use, or in a workspace that
// picks by itself, whatever it picks, with no pick of the user's left. With no account left it
// changes nothing.
func (a *app) runUseNext(cmd *cobra.Command, o useOptions) error {
	m, ws, err := a.here()
	if err != nil {
		return err
	}
	readings, err := ratelimit.NewStore(m.Dirs.State).All()
	if err != nil {
		return err
	}
	current, _ := m.Account(ws, profile.AgentClaude)
	leave := current.Name
	if ws.Pick == profile.PickLeastUsed {
		leave = "" // the account in use is already the best left, unless the user picked it
	}
	next, ok := ratelimit.Next(ws.Pool(profile.AgentClaude), leave, func(name string) (ratelimit.Reading, bool) {
		r, ok := readings[name]
		return r, ok
	}, time.Now())
	if !ok {
		return msg.New("workspace.no_spare_account", map[string]string{"workspace": ws.Name})
	}
	return a.switchTo(cmd, m, ws, profile.AgentClaude, next.Account, o)
}

// runUseSwitch picks name for its agent in the current folder's workspace.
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
	if o.resume && ag != profile.AgentClaude {
		return msg.New("session.resume_unsupported", map[string]string{"agent": string(ag)})
	}
	return a.switchTo(cmd, m, ws, ag, name, o)
}

// switchTo makes name the account of ag in ws and, with --continue, resumes there the newest
// session of this folder of the account used before. With --next in a workspace that picks by
// itself, name is what it picks, so the user's pick goes instead of a new one being made.
func (a *app) switchTo(cmd *cobra.Command, m workspace.Machine, ws profile.Workspace, ag profile.Agent, name string, o useOptions) error {
	before, _ := m.Account(ws, ag)
	auto := o.next && ws.Pick == profile.PickLeastUsed
	source, chosen := before, ""
	var err error
	if o.resume {
		if source, err = a.lastUsed(m, ws, before); err != nil {
			return err
		}
	}
	if o.pick {
		// Asked before switching: with nothing to pick, or no terminal to ask in, the
		// account in use stays.
		if chosen, err = a.pickTranscript(cmd, source); err != nil {
			return err
		}
	}
	err = changeSelection(m, func(sel state.Selection) {
		if auto {
			delete(sel[ws.Name], string(ag))
			return
		}
		if sel[ws.Name] == nil {
			sel[ws.Name] = map[string]string{}
		}
		sel[ws.Name][string(ag)] = name
	})
	if err != nil {
		return err
	}
	p := a.printer()
	var reading ratelimit.Reading // an account with no reading, or one of Codex, is not limited
	if ag == profile.AgentClaude {
		if reading, _, err = ratelimit.NewStore(m.Dirs.State).Load(name); err != nil {
			return err
		}
	}
	now := time.Now()
	if a.json {
		limited, until := limitJSON(reading, now)
		return p.JSON(a.command, map[string]any{"workspace": ws.Name, "agent": ag, "account": name, "previous": before.Name,
			"limited": limited, "limited_until": until}, nil)
	}
	if auto {
		p.Line(msg.Text("use.reset_least_used", map[string]string{"workspace": ws.Name, "account": name, "agent": string(ag)}))
	} else {
		p.Line(msg.Text("use.switched", map[string]string{"workspace": ws.Name, "account": name, "agent": string(ag)}))
		if ag == profile.AgentClaude && ws.Pick == profile.PickLeastUsed {
			p.Line(msg.Text("use.until_limit", map[string]string{"account": name}))
		}
	}
	if !o.resume {
		a.warnInSession(m, ws, ag, name)
	}
	a.warnTokens(cmd.Context(), m, []string{name})
	if limit, ok := limitCell(reading, now); ok {
		p.WarnLine(msg.Text("use.limited", map[string]string{"account": name, "limit": limit}))
	}
	if !o.resume {
		return nil
	}
	if chosen != "" {
		return a.resumePath(chosen)
	}
	return a.resume(source)
}

// lastUsed is the Claude account whose session in this folder --continue carries on: the one
// in use until now. A workspace that picks by itself has moved on by the time the user types
// the command a limit notification gave, so there it is the account of the pool with the
// newest session here; in use when none has one (ADR 0063).
func (a *app) lastUsed(m workspace.Machine, ws profile.Workspace, inUse profile.Account) (profile.Account, error) {
	if ws.Pick != profile.PickLeastUsed {
		return inUse, nil
	}
	found, newest := inUse, time.Time{}
	for _, name := range ws.Pool(profile.AgentClaude) {
		acct := m.Profile.Accounts[name]
		list, err := a.transcripts(agent.AccountDir(m.Dirs, acct), 1)
		if err != nil {
			return inUse, err
		}
		if len(list) > 0 && list[0].ModTime.After(newest) {
			found, newest = acct, list[0].ModTime
		}
	}
	return found, nil
}

// transcripts lists the sessions of the current folder in the account folder dir, last
// written first, limit at most; the folder is also tried with its links resolved.
func (a *app) transcripts(dir string, limit int) ([]claude.Transcript, error) {
	cwd, _ := os.Getwd()
	project := a.getenv("CLAUDE_CODE_PROJECT_DIR_NAME")
	list, err := claude.Transcripts(dir, cwd, project, limit)
	if len(list) == 0 && err == nil {
		if physical, rerr := filepath.EvalSymlinks(cwd); rerr == nil && physical != cwd {
			list, err = claude.Transcripts(dir, physical, project, limit)
		}
	}
	if err != nil {
		return nil, msg.IOError(msg.Text("io.read", nil), filepath.Join(dir, "projects"), err)
	}
	return list, nil
}

// notInPool refuses an account the workspace's pool for agent does not list, suggesting the
// nearest name in it when the name is not an account of the profile.
func notInPool(cmd *cobra.Command, m workspace.Machine, ws profile.Workspace, name string, ag profile.Agent) error {
	if ag == "" {
		// The account of no agent: name the first agent the workspace allows.
		agents := profile.Agents()
		ag = agents[0]
		if i := slices.IndexFunc(agents, func(a profile.Agent) bool { return len(ws.Pool(a)) > 0 }); i >= 0 {
			ag = agents[i]
		}
	}
	detail := msg.Text("usage.not_in_pool", map[string]string{"name": name, "agent": string(ag), "workspace": ws.Name})
	// An account of the profile is what was meant, not a typo of another one.
	if _, known := m.Profile.Accounts[name]; !known {
		if s := nearest(name, ws.AccountNames()); s != "" {
			return suggest(cmd, detail, name, s)
		}
		detail = msg.Text("usage.unknown_account", map[string]string{"name": name})
		return unknownName(cmd, detail, name, nil, msg.Text("usage.why_account", nil), "sqd account list")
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
	list, err := a.transcripts(dir, pickLimit)
	if err != nil {
		return "", err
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
	return ws.AccountNames(), cobra.ShellCompDirectiveNoFileComp
}
