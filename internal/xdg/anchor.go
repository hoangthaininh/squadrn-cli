package xdg

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"syscall"
)

// AnchorFile is the record of squadrn's folders that sync writes in the data folder, so a
// command that a session runs finds them through the session's account even when its $HOME
// is another one (ADR 0043).
const AnchorFile = "dirs.json"

// maxAnchor bounds how much of an anchor file is read; a real one is a few hundred bytes.
const maxAnchor = 64 << 10

// Anchor is the content of AnchorFile: the home that ~ expands to and the three folders.
type Anchor struct {
	Schema int    `json:"schema"`
	Home   string `json:"home"`
	Config string `json:"config"`
	Data   string `json:"data"`
	State  string `json:"state"`
}

// AnchorFor is the anchor that records home and dirs.
func AnchorFor(home string, dirs Dirs) Anchor {
	return Anchor{Schema: 1, Home: home, Config: dirs.Config, Data: dirs.Data, State: dirs.State}
}

// Dirs returns the folders the anchor records.
func (a Anchor) Dirs() Dirs { return Dirs{Config: a.Config, Data: a.Data, State: a.State} }

// Marshal encodes the anchor indented, ending with a newline.
func (a Anchor) Marshal() []byte {
	b, err := json.MarshalIndent(a, "", "  ")
	if err != nil {
		panic("xdg: " + err.Error()) // only strings and an int
	}
	return append(b, '\n')
}

// AccountVar is the variable that names an agent's account folder.
type AccountVar struct{ Agent, Name string }

// AccountVars holds the variable of each agent of profile.Agents, which this package cannot
// import; a test in workspace checks the two agree and that the adapter sets it.
var AccountVars = []AccountVar{{"claude", "CLAUDE_CONFIG_DIR"}, {"codex", "CODEX_HOME"}}

// Session returns the home and folders for a command that a Claude Code or Codex session
// runs: its launcher, hooks, status line and API key helper. When one of AccountVars is a squadrn account folder, <data>/accounts/<agent>/<name>, and <data> holds
// a valid anchor recording that same <data>, the anchor decides: the session belongs to
// that install whatever $HOME its parent gave it. Otherwise it is Home and DirsFor.
func Session(getenv func(string) string) (string, Dirs, error) {
	for _, v := range AccountVars {
		if a, ok := accountAnchor(getenv(v.Name)); ok {
			return a.Home, a.Dirs(), nil
		}
	}
	home, err := Home(getenv)
	if err != nil {
		return "", Dirs{}, err
	}
	return home, DirsFor(home, getenv), nil
}

// AccountSession is Session through configDir, the value of the session's own AccountVar, and
// nothing else; false when that is no squadrn account folder. For what a repository must not
// steer: its .claude/settings.json can set SQUADRN_HOME and CODEX_HOME for a hook of Claude Code,
// and not HOME or CLAUDE_CONFIG_DIR (tried on 2.1.352).
func AccountSession(configDir string) (string, Dirs, bool) {
	a, ok := accountAnchor(configDir)
	return a.Home, a.Dirs(), ok
}

// accountAnchor reads the anchor of the install that owns the account folder configDir.
func accountAnchor(configDir string) (Anchor, bool) {
	if !filepath.IsAbs(configDir) {
		return Anchor{}, false
	}
	agentDir := filepath.Dir(filepath.Clean(configDir))
	accounts := filepath.Dir(agentDir)
	if filepath.Base(accounts) != "accounts" {
		return Anchor{}, false
	}
	name := filepath.Base(agentDir)
	if !slices.ContainsFunc(AccountVars, func(v AccountVar) bool { return v.Agent == name }) {
		return Anchor{}, false
	}
	data := filepath.Dir(accounts)
	a, ok := ReadAnchor(filepath.Join(data, AnchorFile))
	if !ok || a.Data != data {
		return Anchor{}, false
	}
	return a, true
}

// ReadAnchor reads an anchor file. It is valid only as a regular file of the current user
// that neither group nor others can write, holding schema 1 and absolute, clean paths:
// anything else could point a session at someone else's profile.
func ReadAnchor(path string) (Anchor, bool) {
	f, err := os.Open(path) //nolint:gosec // squadrn's own data folder
	if err != nil {
		return Anchor{}, false
	}
	defer func() { _ = f.Close() }()
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() || fi.Mode().Perm()&0o022 != 0 || !ownedByMe(fi) {
		return Anchor{}, false
	}
	if lfi, err := os.Lstat(path); err != nil || !lfi.Mode().IsRegular() {
		return Anchor{}, false // a link could be swapped after the check above
	}
	b, err := io.ReadAll(io.LimitReader(f, maxAnchor+1))
	if err != nil || len(b) > maxAnchor {
		return Anchor{}, false
	}
	var a Anchor
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&a); err != nil || a.Schema != 1 {
		return Anchor{}, false
	}
	for _, p := range []string{a.Home, a.Config, a.Data, a.State} {
		if !filepath.IsAbs(p) || filepath.Clean(p) != p {
			return Anchor{}, false
		}
	}
	return a, true
}

func ownedByMe(fi os.FileInfo) bool {
	st, ok := fi.Sys().(*syscall.Stat_t)
	return ok && int64(st.Uid) == int64(os.Getuid())
}
