package shim

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/agent/claude"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
	"github.com/hoangthaininh/squadrn-cli/internal/workspace"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

const (
	settingsFlag = "--settings"
	sourcesFlag  = "--setting-sources"
)

// Why a --settings file cannot be read, besides an error of the system.
var (
	errNotFile  = errors.New("not a regular file")
	errTooLarge = errors.New("too large")
)

// maxSettings is how large a --settings file Claude Code takes (CLI reference).
const maxSettings = 2 << 20

// settingsFile is a file of settings run writes before the agent starts.
type settingsFile struct {
	path string
	data []byte
}

// arguments is the last step of every way to start an agent in a workspace, at a terminal, in a
// script or inside a session: it puts the workspace's rules on the command line (ADR 0087). It
// returns the variables the user's own settings bring.
func (r Request) arguments(pl *Plan, m workspace.Machine, ws profile.Workspace, acct profile.Account, dirs xdg.Dirs) ([]agent.EnvVar, error) {
	server := servesSessions(r.Agent, r.Args)
	if !server && !opensSession(r.Agent, r.Args, dirs.State) {
		return nil, nil
	}
	pl.session = true
	pl.Inserted = m.LaunchArgs(ws, acct.Agent)
	if server { // remote-control takes settings, and no MCP configuration
		pl.Inserted = slices.DeleteFunc(pl.Inserted, func(s string) bool { return strings.HasPrefix(s, claude.MCPConfigFlag) })
	}
	pl.SettingsFile = m.SettingsFile(ws, acct)
	name, rest := []string{pl.Binary}, r.Args
	if server { // its own name comes first
		name, rest = append(name, r.Args[0]), r.Args[1:]
	}
	var vars []agent.EnvVar
	if acct.Agent == profile.AgentClaude && pl.SettingsFile != "" {
		own, others := takeSettings(rest)
		rest = others
		file, env, err := r.mergeSettings(pl, own, m, ws, dirs)
		if err != nil {
			return nil, err
		}
		vars = env
		if i := slices.Index(pl.Inserted, settingsFlag); i >= 0 {
			pl.Inserted[i+1] = file
		}
	}
	if acct.Agent == profile.AgentClaude && !server && !r.Editor && !ws.Agent.TrustRepos && (!r.StdoutTTY || prints(r.Args)) && !userOnly(rest) {
		// Nobody is asked whether to trust the repository there, so nothing of it loads (Permissions,
		// "What runs before you trust a folder"). A list the user typed comes later and wins.
		pl.Inserted = append(pl.Inserted, sourcesFlag, "user")
	}
	pl.Argv = slices.Concat(name, pl.Inserted, rest)
	return vars, nil
}

// mergeSettings returns the file a session gets with --settings: the workspace's, or one with the
// user's own settings in it too. Of several the user gave, Claude Code would use the last.
func (r Request) mergeSettings(pl *Plan, own []string, m workspace.Machine, ws profile.Workspace, dirs xdg.Dirs) (string, []agent.EnvVar, error) {
	layer := pl.SettingsFile
	if len(own) == 0 {
		return layer, nil, nil
	}
	given := strings.TrimSpace(own[len(own)-1])
	if given == "" || given == layer { // the second from a shim before this one
		return layer, nil, nil
	}
	user, shown, err := r.readSettings(given)
	if err != nil {
		return "", nil, unreadable(shown, err)
	}
	rules, err := os.ReadFile(layer) //nolint:gosec // squadrn's own settings of the workspace
	if errors.Is(err, os.ErrNotExist) {
		return layer, nil, nil // Resolve says that the workspace is not synced
	}
	if err != nil {
		return "", nil, msg.IOError(msg.Text("io.read", nil), layer, err)
	}
	merged, err := claude.MergeSettings(rules, user, m.Env(ws))
	if err != nil {
		return "", nil, unreadable(shown, err)
	}
	if merged.Identity != "" {
		return "", nil, msg.New("launch.settings_identity", map[string]string{"key": merged.Identity, "workspace": ws.Name})
	}
	sum := sha256.Sum256(merged.Settings)
	pl.merged = &settingsFile{path: filepath.Join(launchDir(dirs), hex.EncodeToString(sum[:16])+".json"), data: merged.Settings}
	pl.kept = merged.Kept
	return pl.merged.path, merged.Env, nil
}

// readSettings reads what the user gave with --settings, a file or JSON as it is, and the name to
// show for it, which never is the JSON.
func (r Request) readSettings(given string) (data []byte, shown string, err error) {
	if strings.HasPrefix(given, "{") {
		return []byte(given), msg.Text("launch.settings_inline", nil), nil
	}
	path := given
	if !filepath.IsAbs(path) {
		path = filepath.Join(r.Cwd, path)
	}
	fi, err := os.Stat(path)
	switch {
	case err != nil:
		return nil, given, err
	case !fi.Mode().IsRegular():
		return nil, given, errNotFile
	case fi.Size() > maxSettings:
		return nil, given, errTooLarge
	}
	data, err = os.ReadFile(path) //nolint:gosec // the file the user named
	return data, given, err
}

// unreadable says why the user's settings cannot be used. Claude Code itself starts with a file that
// is not JSON, and without any settings then, so the shim stops instead.
func unreadable(shown string, err error) error {
	reason := msg.Text("launch.settings_not_json", nil)
	var pathErr *os.PathError
	switch {
	case errors.As(err, &pathErr):
		reason = pathErr.Err.Error()
	case errors.Is(err, errNotFile):
		reason = msg.Text("launch.settings_not_file", nil)
	case errors.Is(err, errTooLarge):
		reason = msg.Text("launch.settings_too_large", nil)
	}
	return msg.New("launch.settings_unreadable", map[string]string{"path": shown, "reason": reason})
}

// takeSettings splits args into the values of --settings and the other arguments. What stands
// after -- is a prompt, and a --settings with no value stays for Claude Code to refuse.
func takeSettings(args []string) (values, others []string) {
	for i := 0; i < len(args); i++ {
		switch value, joined := strings.CutPrefix(args[i], settingsFlag+"="); {
		case args[i] == "--":
			return values, append(others, args[i:]...)
		case joined:
			values = append(values, value)
		case args[i] == settingsFlag && i+1 < len(args):
			i++
			values = append(values, args[i])
		default:
			others = append(others, args[i])
		}
	}
	return values, others
}

// userOnly reports whether args have what arguments adds for a script, from a shim before this one.
func userOnly(args []string) bool {
	i := slices.Index(args, sourcesFlag)
	return i >= 0 && i+1 < len(args) && args[i+1] == "user"
}

// prints reports whether args ask for one answer and no session at the terminal: -p or --print,
// also in one word with -c, as in -cp. The other short flags that can stand before others take a
// value, so what follows them is not a flag: -wpay is a worktree called pay.
func prints(args []string) bool {
	for _, arg := range args {
		if arg == "--" {
			return false
		}
		if arg == "--print" {
			return true
		}
		if short, ok := strings.CutPrefix(arg, "-"); ok && strings.HasPrefix(strings.TrimLeft(short, "c"), "p") {
			return true
		}
	}
	return false
}

// launchDir holds the merged settings of sessions started with a --settings of the user's own. A
// session reads its file again while it runs, and so does one it starts in the background.
func launchDir(dirs xdg.Dirs) string { return filepath.Join(dirs.State, "launch") }

// keepLaunch is how long a file there stays after the last start that used it.
const keepLaunch = 30 * 24 * time.Hour

// write puts the file in place, for its user only. One that is there already is the same, as its
// content names it; its time says it is in use.
func (f settingsFile) write(now time.Time) error {
	if os.Chtimes(f.path, now, now) == nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(f.path), 0o700); err != nil {
		return msg.IOError(msg.Text("io.create", nil), filepath.Dir(f.path), err)
	}
	if err := state.WriteAtomic(f.path, f.data, 0o600); err != nil {
		return msg.IOError(msg.Text("io.write", nil), f.path, err)
	}
	return nil
}

// PruneLaunch deletes the merged settings no start has used for 30 days. What cannot be deleted
// waits for the next sync.
func PruneLaunch(dirs xdg.Dirs, now time.Time) {
	entries, err := os.ReadDir(launchDir(dirs))
	if err != nil {
		return
	}
	for _, e := range entries {
		if fi, err := e.Info(); err == nil && now.Sub(fi.ModTime()) > keepLaunch {
			_ = os.Remove(filepath.Join(launchDir(dirs), e.Name()))
		}
	}
}
