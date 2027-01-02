package hook

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
	"github.com/hoangthaininh/squadrn-cli/internal/usage"
	"github.com/hoangthaininh/squadrn-cli/internal/workspace"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// NotifyLimit runs when a turn ends on a rate limit (StopFailure, error rate_limit). It marks
// the session's account limited until its reset, and asks Claude Code to show a desktop
// notification that names the account of the workspace's pool to switch to (ADR 0046). It
// never changes the session, and leaves an account that has room as it is: then the server is busy, and no
// other account helps. It also runs when Claude Code refuses the account itself, and records that, so that
// nothing offers the account until it works again (ADR 0086): Claude Code ignores what a StopFailure hook does apart from
// terminalSequence, and the hook always exits 0.
const NotifyLimit = "notify-limit"

// rateLimit is the error of a StopFailure input for a rate limit (Hooks, "StopFailure input").
const rateLimit = "rate_limit"

// now is the time the hook marks the account at; tests replace it.
var now = time.Now

func notifyLimit(in Input, getenv func(string) string) Result {
	if in.Error != rateLimit && !usage.Refusal(in.Error) {
		return Result{Exit: ExitAllow}
	}
	home, dirs, err := xdg.Session(getenv)
	if err != nil {
		return Result{Exit: ExitAllow}
	}
	account, ok := workspace.SessionHomes(dirs, home).Named(profile.AgentClaude, getenv("CLAUDE_CONFIG_DIR"))
	if !ok {
		return Result{Exit: ExitAllow} // a session squadrn did not start
	}
	at := now()
	store := usage.NewStore(dirs.State)
	if in.Error != rateLimit {
		if err := store.MarkRefused(account, in.Error, at); err != nil {
			return Result{Exit: ExitAllow, Stderr: msg.Text("hook.log.refused_failed", map[string]string{"account": account}) + "\n"}
		}
		if m, err := workspace.Load(dirs, home, getenv, ""); err == nil {
			unpin(m, account)
		}
		return Result{Exit: ExitAllow}
	}
	if r, ok, err := store.Load(account); err == nil && ok && r.HasRoom(at) {
		return notify(getenv, msg.Text("hook.limit.busy", map[string]string{"account": account}))
	}
	r, window, err := store.MarkLimited(account, at)
	if err != nil {
		return Result{Exit: ExitAllow, Stderr: msg.Text("hook.log.limit_failed", map[string]string{"account": account}) + "\n"}
	}
	parts := []string{limitText(r, window, account, at)}
	// The pools come from the approved snapshot (INV-11); without one there is nothing to pick.
	if m, err := workspace.Load(dirs, home, getenv, ""); err == nil {
		unpin(m, account)
		if next, ok := nextAccount(m, getenv("SQUADRN_WORKSPACE"), account, store, at); ok {
			parts = append(parts, msg.Text("hook.limit.switch", map[string]string{"account": next}))
		}
	}
	return notify(getenv, strings.Join(parts, " "+msg.Text("statusline.separator", nil)+" "))
}

func notify(getenv func(string) string, body string) Result {
	out, err := json.Marshal(map[string]string{"terminalSequence": notification(getenv, msg.Text("hook.limit.title", nil), body)})
	if err != nil {
		return Result{Exit: ExitAllow}
	}
	return Result{Exit: ExitAllow, Stdout: string(out) + "\n", event: body}
}

// limitText says which limit the account hit and, when known, until when.
func limitText(r usage.Reading, window, account string, at time.Time) string {
	var text string
	switch window {
	case usage.FiveHour:
		text = msg.Text("hook.limit.five_hour", map[string]string{"account": account})
	case usage.SevenDay:
		text = msg.Text("hook.limit.seven_day", map[string]string{"account": account})
	default:
		text = msg.Text("hook.limit.unknown", map[string]string{"account": account})
	}
	if until, _ := r.Limited(at); !until.IsZero() {
		text = msg.Text("hook.limit.until", map[string]string{"limit": text, "time": clock(until, at)})
	}
	return text
}

// unpinWait is how long the hook waits for the state lock to drop a pick.
const unpinWait = time.Second

// unpin forgets account, which just hit its limit, as the sqd use pick of the workspaces that
// pick the least used account, or is refused: a pick there, often the one an earlier notification suggested,
// would otherwise turn the picking off for good (ADR 0063). In a workspace that does not pick
// by itself the choice stays the user's. When another command holds the lock the pick stays.
func unpin(m workspace.Machine, account string) {
	agent := string(profile.AgentClaude)
	var names []string
	for name, ws := range m.Profile.Workspaces {
		if ws.Pick == profile.PickLeastUsed && m.Selection[name][agent] == account {
			names = append(names, name)
		}
	}
	if len(names) > 0 {
		_ = state.DropSelection(m.Dirs.State, agent, account, names, unpinWait)
	}
}

// nextAccount is the account to switch to from current in the pool of the workspace called
// name, the session's; outside a workspace there is none.
func nextAccount(m workspace.Machine, name, current string, store usage.Store, at time.Time) (string, bool) {
	ws, ok := m.Profile.Workspaces[name]
	if !ok {
		return "", false
	}
	load := func(account string) (usage.Reading, bool) {
		r, ok, err := store.Load(account)
		return r, ok && err == nil
	}
	c, ok := usage.Next(ws.Pool(profile.AgentClaude), current, load, at)
	return c.Account, ok
}

// notification is a desktop notification in the form the terminal reads, from the escape
// sequences Claude Code lets a hook emit (Hooks, "Emit terminal notifications"): OSC 99 for
// Kitty, OSC 777 for Ghostty and Warp, OSC 9 for iTerm2, WezTerm and Windows Terminal, and a
// bare BEL elsewhere, as a terminal that does not read one may print it.
func notification(getenv func(string) string, title, body string) string {
	title, body = plain(title), plain(body)
	switch program := getenv("TERM_PROGRAM"); {
	case getenv("KITTY_WINDOW_ID") != "":
		return "\x1b]99;;" + body + "\x1b\\"
	case program == "ghostty" || program == "WarpTerminal":
		return "\x1b]777;notify;" + title + ";" + body + "\x07"
	case program == "iTerm.app" || program == "WezTerm" || getenv("WT_SESSION") != "":
		return "\x1b]9;" + body + "\x07"
	}
	return "\x07"
}

// plain drops control characters, so a value can never end the sequence early.
func plain(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || (r >= 0x7f && r <= 0x9f) {
			return -1
		}
		return r
	}, s)
}

// clock shows t in local time: the time of day when it is within a day of at, else the date
// too.
func clock(t, at time.Time) string {
	t = t.Local()
	if t.Sub(at) < 24*time.Hour {
		return t.Format("15:04")
	}
	return t.Format("Jan 2 15:04")
}
