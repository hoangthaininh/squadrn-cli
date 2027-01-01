package cli

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/session"
	"github.com/hoangthaininh/squadrn-cli/internal/shim"
	ratelimit "github.com/hoangthaininh/squadrn-cli/internal/usage"
)

const startProfile = `schema = 1
[account.aa]
agent = "claude"
auth  = "subscription"
[account.bb]
agent = "claude"
auth  = "subscription"
[account.cc]
agent = "claude"
auth  = "subscription"
[workspace.acme]
dir    = "%s"
claude = ["aa", "bb", "cc"]
`

// starter is a synced machine whose current folder is in workspace acme, with three accounts.
func starter(t *testing.T) (env map[string]string, stateDir string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "acme")
	env = newMachine(t, dir)
	profile := filepath.Join(env["HOME"], ".config", "squadrn", "profile", "squadrn.toml")
	if err := os.MkdirAll(filepath.Dir(profile), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(profile, []byte(strings.Replace(startProfile, "%s", dir, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	onTerminal(t, env, nil, "sync", "--yes")
	return env, filepath.Join(env["HOME"], ".local", "state", "squadrn")
}

// startAsk runs sqd start up to the session it would open, the answers typed one per line; no
// answers at all is no terminal. It returns the request and what was asked.
func startAsk(t *testing.T, env map[string]string, answers []string, name string, o startOptions) (shim.Request, string, error) {
	t.Helper()
	in := tempFile(t, "stdin")
	if _, err := in.WriteString(strings.Join(answers, "\n") + "\n"); err != nil {
		t.Fatal(err)
	}
	if _, err := in.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	stderr := tempFile(t, "stderr")
	a := &app{stdin: in, stdout: tempFile(t, "stdout"), stderr: stderr, getenv: func(k string) string { return env[k] },
		color: "never", isTerminal: func(*os.File) bool { return answers != nil }}
	r, err := a.startRequest(findCommand(a.newRootCmd(), "start"), name, o)
	return r, readFile(t, stderr), err
}

func record(t *testing.T, stateDir string, s session.Session) {
	t.Helper()
	s.Agent, s.Started, s.Since, s.Updated = "claude", time.Now(), time.Now(), time.Now()
	if s.Workspace == "" {
		s.Workspace = "acme"
	}
	if s.State == "" {
		s.State = session.Idle
	}
	if err := session.NewStore(stateDir).Save(s); err != nil {
		t.Fatal(err)
	}
}

const (
	idOne = "11111111-2222-4333-8444-555555555555"
	idTwo = "21111111-2222-4333-8444-555555555555"
)

// Enter takes the account in use while it is free, and then the first free one that has room.
func TestStart_AsksForNameAndAccount(t *testing.T) {
	env, state := starter(t)
	for _, step := range []struct {
		name    string
		before  func()
		answers []string
		account string
		asked   string
	}{
		{"all free", func() {}, []string{"pay-api", ""}, "aa", "one of aa, bb, cc (Enter for aa)"},
		{"a name asked again", func() {}, []string{"", "Pay API", "pay-api", ""}, "aa", `invalid name "Pay API"`},
		{"an account asked again", func() {}, []string{"pay-api", "zz", "cc"}, "cc", `unknown account "zz"`},
		{"the one in use is busy", func() { record(t, state, session.Session{ID: idOne, Account: "aa", Name: "other"}) },
			[]string{"pay-api", ""}, "bb", "one of aa [session open], bb, cc (Enter for bb)"},
		{"the next one is at its limit", func() {
			if _, _, err := ratelimit.NewStore(state).MarkLimited("bb", time.Now()); err != nil {
				t.Fatal(err)
			}
		}, []string{"pay-api", ""}, "cc", "(Enter for cc)"},
		{"a name that is open", func() {}, []string{"other", "pay-api", "aa"}, "aa", "An open session has the name other already."},
		{"none is free", func() { record(t, state, session.Session{ID: idTwo, Account: "cc", Name: "third"}) },
			[]string{"pay-api", ""}, "aa", "(Enter for aa)"},
	} {
		step.before()
		r, asked, err := startAsk(t, env, step.answers, "", startOptions{})
		if err != nil || r.Account != step.account || !r.Explicit || !slices.Equal(r.Args, []string{"--name", "pay-api"}) {
			t.Errorf("%s: account %q, args %q, %v; want %s\n%s", step.name, r.Account, r.Args, err, step.account, asked)
		}
		if !strings.Contains(asked, step.asked) {
			t.Errorf("%s: asked %q, want %q in it", step.name, asked, step.asked)
		}
	}
}

// Without a terminal nothing is asked: the name has to be there, the account is the one in use.
func TestStart_WithoutATerminal(t *testing.T) {
	env, _ := starter(t)
	if _, _, err := startAsk(t, env, nil, "", startOptions{}); err == nil || !strings.Contains(err.Error(), "missing session name") {
		t.Errorf("no name: %v", err)
	}
	if r, asked, err := startAsk(t, env, nil, "pay-api", startOptions{}); err != nil || r.Account != "aa" || strings.Contains(asked, "Account") {
		t.Errorf("account %q, %v, asked %q", r.Account, err, asked)
	}
	if r, _, err := startAsk(t, env, []string{}, "pay-api", startOptions{account: "cc"}); err != nil || r.Account != "cc" {
		t.Errorf("--account: %q, %v", r.Account, err)
	}
}

// A name is open while its session is: not after it ended, went away without a word, or in
// another workspace.
func TestStart_RefusesANameThatIsOpen(t *testing.T) {
	env, state := starter(t)
	dir, err := os.MkdirTemp("", "sq")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	gone := filepath.Join(dir, "gone")
	for _, tt := range []struct {
		name string
		s    session.Session
		open bool
	}{
		{"open, no inbox", session.Session{}, true},
		{"ended", session.Session{State: session.Ended}, false},
		{"its inbox is gone", session.Session{Address: session.Address(gone)}, false},
		{"another workspace", session.Session{Workspace: "globex"}, false},
	} {
		tt.s.ID, tt.s.Account, tt.s.Name, tt.s.Cwd = idOne, "bb", "pay-api", "/w"
		record(t, state, tt.s)
		_, _, err := startAsk(t, env, nil, "pay-api", startOptions{})
		var e *msg.Error
		if got := errors.As(err, &e) && e.Code == "session.name_open"; got != tt.open {
			t.Errorf("%s: %v", tt.name, err)
		}
	}
	l, err := net.Listen("unix", gone)
	if err != nil {
		t.Skip("no sockets here") // the sandbox of a coding agent
	}
	defer func() { _ = l.Close() }()
	record(t, state, session.Session{ID: idOne, Account: "bb", Name: "pay-api", Address: session.Address(gone)})
	if _, _, err := startAsk(t, env, nil, "pay-api", startOptions{}); err == nil {
		t.Error("a session with an inbox is not open")
	}
}

func TestInRepository(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{"repo/.git", "repo/a/b", "plain", "tree/a"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "tree", ".git"), []byte("gitdir: x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for d, want := range map[string]bool{"repo": true, "repo/a/b": true, "tree/a": true, "plain": false} {
		if got := inRepository(filepath.Join(root, d)); got != want {
			t.Errorf("%s: %v", d, got)
		}
	}
}
