package hook

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
	"github.com/hoangthaininh/squadrn-cli/internal/workspace"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// askApproval leaves it to a person when Claude runs a command of squadrn's that approves a change
// of the profile, and says which one (ADR 0089). squadrn itself cannot tell Claude's commands from
// those the user types after !, which no hook sees.
func askApproval(ctx context.Context, in Input, getenv func(string) string) Result {
	allow := Result{Exit: ExitAllow}
	command, _ := in.ToolInput["command"].(string)
	if !strings.Contains(command, "sqd") && !strings.Contains(command, "squadrn") {
		return allow
	}
	c := &checker{secretsOnly: true}
	c.visit = func(argv []arg) {
		if c.approval == "" && len(argv) > 0 {
			c.approval = approval(argv, func() string { return unapproved(getenv) })
		}
	}
	if !runChecker(ctx, c, command) || c.approval == "" || sessionSafety(in, getenv) == profile.SafetyOff {
		return allow
	}
	if getenv("CLAUDE_PROJECT_DIR") == "" && getenv("CODEX_HOME") != "" {
		// Codex runs the command when a hook answers ask, which it does not support yet (Codex docs,
		// Hooks, "PreToolUse"), so the person runs it instead.
		return Result{Exit: ExitBlock, Stderr: msg.Escape(c.approval) + "\n" + msg.Text("hook.bash.intended", nil) + "\n"}
	}
	return ask(c.approval)
}

// approval is the question for a squadrn command that approves something, "" for any other.
// change says what of the profile waits for an approval, "" for nothing.
func approval(argv []arg, change func() string) string {
	if name := filepath.Base(argv[0].value); name != "sqd" && name != "squadrn" {
		return ""
	}
	var words []string
	flags := map[string]bool{}
	for _, a := range argv[1:] {
		if name, value, _ := strings.Cut(a.value, "="); strings.HasPrefix(name, "-") {
			flags[name] = value != "false"
		} else {
			words = append(words, a.value)
		}
	}
	sub := func(names ...string) bool { return len(words) >= len(names) && slices.Equal(words[:len(names)], names) }
	yes := flags["--yes"] || flags["-y"] || flags["-yq"] || flags["-qy"]
	question := func(what, look string) string {
		text := msg.Text("hook.approves", map[string]string{"what": what})
		if look != "" {
			text += " " + msg.Text("hook.approves.look", map[string]string{"command": look})
		}
		return text
	}
	switch {
	case flags["--dry-run"]:
		return ""
	case flags["--commit"]:
		return question(msg.Text("hook.approves.commit", nil), "--dry-run")
	case !yes:
		return ""
	case sub("profile", "pull"):
		return question(msg.Text("hook.approves.pull", nil), "sqd profile pull --dry-run")
	case sub("init") && flags["--profile"]:
		return question(msg.Text("hook.approves.init", nil), "")
	case sub("sync"):
		if what := change(); what != "" {
			return question(what, "sqd sync --dry-run")
		}
	}
	return ""
}

// maxGrants is how many changes a question names.
const maxGrants = 3

// unapproved says what of the profile sqd sync would approve, "" for nothing. A profile shared
// through a remote is approved by sqd profile pull, never by sync.
func unapproved(getenv func(string) string) string {
	home, dirs, ok := sessionDirs(getenv)
	if !ok {
		return msg.Text("hook.approves.unknown", nil)
	}
	path, err := workspace.ProfilePath(dirs, home, getenv)
	if err != nil {
		return ""
	}
	dir := filepath.Dir(path)
	if shared, err := os.ReadFile(filepath.Join(dir, ".git", "config")); err == nil && bytes.Contains(shared, []byte("[remote ")) { //nolint:gosec // squadrn's profile folder
		return ""
	}
	now, err := os.ReadFile(path) //nolint:gosec // the profile
	if err != nil {
		return "" // sync says what is wrong
	}
	instructions, _ := os.ReadFile(filepath.Join(dir, "AGENTS.md")) //nolint:gosec // the profile's instructions
	snap, _, err := state.ReadSnapshot(dirs.State, dir)
	if err == nil && bytes.Equal(snap.Data, now) && bytes.Equal(snap.Instructions, instructions) {
		return ""
	}
	next, err := profile.Parse(now, home, nil)
	if err != nil {
		return "" // sync refuses it
	}
	old, err := profile.Parse(snap.Data, home, nil)
	if err != nil {
		old = nil
	}
	grants := profile.Grants(old, next)
	if len(grants) == 0 {
		return msg.Text("hook.approves.change", nil)
	}
	var parts []string
	for _, g := range grants[:min(len(grants), maxGrants)] {
		parts = append(parts, g.Workspace+" "+g.Text())
	}
	what := strings.Join(parts, "; ")
	if more := len(grants) - maxGrants; more > 0 {
		what += msg.Text("hook.approves.more", map[string]string{"count": strconv.Itoa(more)})
	}
	return what
}

// sessionDirs finds squadrn's folders as approvedWorkspace does, through what a repository cannot
// set.
func sessionDirs(getenv func(string) string) (string, xdg.Dirs, bool) {
	account := getenv("CLAUDE_CONFIG_DIR")
	if getenv("CLAUDE_PROJECT_DIR") != "" && account == "" {
		return ownSession(getenv)
	}
	if getenv("CLAUDE_PROJECT_DIR") == "" {
		account = getenv("CODEX_HOME")
	}
	return xdg.AccountSession(account)
}
