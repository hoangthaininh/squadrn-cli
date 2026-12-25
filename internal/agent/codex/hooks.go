package codex

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

// HooksFile is where Codex reads the user's hooks, in CODEX_HOME (Codex docs, Hooks, "Where
// Codex looks for hooks").
const HooksFile = "hooks.json"

// hookGroup is one entry of an event's list in hooks.json.
type hookGroup struct {
	Matcher string        `json:"matcher,omitempty"`
	Hooks   []hookHandler `json:"hooks"`
}

type hookHandler struct {
	Type    string `json:"type"`
	Command string `json:"command"`
	Timeout int    `json:"timeout,omitempty"` // seconds
	Async   bool   `json:"async,omitempty"`
}

type eventHook struct {
	event string // as in hooks.json
	group hookGroup
}

// hooks are the hooks sync adds to an account's hooks.json. Codex runs a hook only once the
// user has reviewed its exact definition, and asks again when it changes, so nothing here may
// change without need: a test holds the text (ADR 0072).
//
// Codex runs a command in the user's login shell, which may be fish, so it uses only what
// every shell has. Without the binary the guard blocks, as Claude's does (ADR 0017).
func (c *Codex) hooks() []eventHook {
	binary := shellQuote(c.host.Binary)
	missing := shellQuote(msg.Text("hook.binary_missing", map[string]string{"path": c.host.Binary}))
	// Records the session for sqd ps, in the background so no turn waits for it; it never fails.
	track := func(event string, timeout int, async bool) eventHook {
		return eventHook{event, hookGroup{Hooks: []hookHandler{{
			Type: "command", Timeout: timeout, Async: async,
			Command: "test -x " + binary + " && " + binary + " internal hook track-codex-session; true",
		}}}}
	}
	return []eventHook{
		{"PreToolUse", hookGroup{Matcher: "Bash", Hooks: []hookHandler{{
			Type: "command", Timeout: 10,
			Command: "test -x " + binary + " || echo " + missing + " >&2; " + binary + " internal hook guard-bash || exit 2",
		}}}},
		track("SessionStart", 10, true),
		track("UserPromptSubmit", 10, true),
		track("PermissionRequest", 10, true),
		track("PostToolUse", 10, true),
		track("Stop", 10, true),
		// Three seconds is the most Codex allows these two, and SessionEnd is never async.
		track("Interrupt", 3, true),
		track("SessionEnd", 3, false),
	}
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func (h eventHook) json() []byte {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(h.group); err != nil {
		panic("codex: " + err.Error()) // only strings and numbers
	}
	return bytes.TrimSpace(b.Bytes())
}

// HooksToReview counts squadrn's hooks in the account folder home that the user has not
// reviewed yet, so Codex skips them. Codex keeps the reviews in config.toml, under
// [hooks.state]; its docs do not describe that table (checked on 0.171.0 and 0.180.0), and a
// hook changed since its review is not told apart. Asking Codex would open connections, which
// doctor never does (INV-9).
func (c *Codex) HooksToReview(home string) (int, error) {
	data, err := os.ReadFile(filepath.Join(home, HooksFile)) //nolint:gosec // squadrn's own account folder
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	var file struct {
		Hooks map[string][]json.RawMessage `json:"hooks"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return 0, err
	}
	var config struct {
		Features map[string]any `toml:"features"`
		Hooks    struct {
			State map[string]any `toml:"state"`
		} `toml:"hooks"`
	}
	if data, err = os.ReadFile(filepath.Join(home, "config.toml")); err == nil { //nolint:gosec // squadrn's own account folder
		err = toml.Unmarshal(data, &config)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return 0, err
	}
	if config.Features["hooks"] == false || config.Features["codex_hooks"] == false {
		return 0, nil // the user turned hooks off
	}
	// The keys are <path of hooks.json>:<event>:<group>:<hook>; a project's hooks.json, which
	// Codex reviews by itself, has another path. The folder may be reached through a link.
	paths := []string{filepath.Join(home, HooksFile)}
	if target, err := filepath.EvalSymlinks(home); err == nil {
		paths = append(paths, filepath.Join(target, HooksFile))
	}
	reviewed := func(id string) bool {
		return slices.ContainsFunc(paths, func(path string) bool { _, ok := config.Hooks.State[path+id]; return ok })
	}
	n := 0
	for _, h := range c.hooks() {
		for i, group := range file.Hooks[h.event] {
			if sameJSON(group, h.json()) && !reviewed(":"+snake(h.event)+":"+strconv.Itoa(i)+":0") {
				n++
			}
		}
	}
	return n, nil
}

func sameJSON(a, b []byte) bool {
	var x, y any
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
		return false
	}
	ax, _ := json.Marshal(x)
	by, _ := json.Marshal(y)
	return bytes.Equal(ax, by)
}

// snake is an event name as Codex writes it in the key of a review: pre_tool_use.
func snake(event string) string {
	var b strings.Builder
	for i, r := range event {
		if r >= 'A' && r <= 'Z' {
			if i > 0 {
				b.WriteByte('_')
			}
			r += 'a' - 'A'
		}
		b.WriteRune(r)
	}
	return b.String()
}
