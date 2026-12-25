package hook

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/hoangthaininh/squadrn-cli/internal/state"
	"github.com/hoangthaininh/squadrn-cli/internal/usage"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// poolProfile gives workspace acme a pool of three Claude accounts.
const poolProfile = `schema = 1
[account.acme-a]
agent = "claude"
plan  = "max"
auth  = "subscription"
[account.acme-b]
agent = "claude"
plan  = "max"
auth  = "subscription"
[account.acme-c]
agent = "claude"
plan  = "max"
auth  = "subscription"
[tier.claude.max]
fast = "haiku"
balanced = "sonnet"
deep = "opus"
[workspace.acme]
dir = "~/acme"
claude = ["acme-a", "acme-b", "acme-c"]
`

var limitNow = time.Date(2026, 12, 15, 9, 0, 0, 0, time.Local)

func limitMachine(t *testing.T) (machine, usage.Store) {
	t.Helper()
	m := newMachine(t, poolProfile)
	m.env["SQUADRN_WORKSPACE"] = "acme"
	m.env["CLAUDE_CONFIG_DIR"] = accountDir(m, "acme-a")
	m.env["TERM_PROGRAM"] = "iTerm.app"
	t.Cleanup(func() { now = time.Now })
	now = func() time.Time { return limitNow }
	return m, usage.NewStore(xdg.DirsFor(m.home, m.getenv).State)
}

func record(t *testing.T, s usage.Store, account string, five float64, resets time.Time) {
	t.Helper()
	r := usage.Reading{Account: account, Agent: "claude", ObservedAt: limitNow.Add(-time.Minute),
		FiveHour: &usage.Window{UsedPercent: five, ResetsAt: resets}}
	if _, err := s.Record(r); err != nil {
		t.Fatal(err)
	}
}

func stopFailure(err string) map[string]any {
	return map[string]any{"hook_event_name": "StopFailure", "session_id": "abc123", "error": err,
		"error_details": "429 Too Many Requests", "last_assistant_message": "API Error: Rate limit reached"}
}

// sequence is the terminalSequence of the hook's output, "" when it printed nothing.
func sequence(t *testing.T, stdout string) string {
	t.Helper()
	if stdout == "" {
		return ""
	}
	var out map[string]string
	if err := json.Unmarshal([]byte(stdout), &out); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	return out["terminalSequence"]
}

func TestNotifyLimit_MarksTheAccountAndNamesTheNextOne(t *testing.T) {
	m, s := limitMachine(t)
	resets := time.Date(2026, 12, 15, 11, 40, 0, 0, time.Local)
	record(t, s, "acme-a", 100, resets)
	record(t, s, "acme-b", 70, resets)
	record(t, s, "acme-c", 20, resets)

	code, stdout, stderr := m.main(t, NotifyLimit, stopFailure("rate_limit"))
	if code != ExitAllow || stderr != "" {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	want := "\x1b]9;acme-a hit its 5-hour limit until 11:40 · sqd use acme-c --continue\x07"
	if got := sequence(t, stdout); got != want {
		t.Errorf("terminalSequence = %q\nwant %q", got, want)
	}
	r, _, _ := s.Load("acme-a")
	if until, limited := r.Limited(limitNow); !limited || !until.Equal(resets) {
		t.Errorf("acme-a limited %v until %v; want until %v", limited, until, resets)
	}
}

func TestNotifyLimit_SkipsAccountsLimitedBefore(t *testing.T) {
	m, s := limitMachine(t)
	record(t, s, "acme-b", 10, limitNow.Add(time.Hour))
	if _, _, err := s.MarkLimited("acme-b", limitNow.Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	_, stdout, _ := m.main(t, NotifyLimit, stopFailure("rate_limit"))
	if got := sequence(t, stdout); !strings.Contains(got, "sqd use acme-c --continue") {
		t.Errorf("terminalSequence = %q; want acme-c, as acme-b is limited", got)
	}
}

func TestNotifyLimit_NoOtherAccountGivesNoCommand(t *testing.T) {
	m, s := limitMachine(t)
	for _, name := range []string{"acme-b", "acme-c"} {
		if _, _, err := s.MarkLimited(name, limitNow.Add(-time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	_, stdout, _ := m.main(t, NotifyLimit, stopFailure("rate_limit"))
	if got := sequence(t, stdout); got != "\x1b]9;acme-a hit a usage limit\x07" {
		t.Errorf("terminalSequence = %q", got)
	}
}

func TestNotifyLimit_OutsideAWorkspaceOnlyMarks(t *testing.T) {
	m, s := limitMachine(t)
	delete(m.env, "SQUADRN_WORKSPACE")
	_, stdout, _ := m.main(t, NotifyLimit, stopFailure("rate_limit"))
	if got := sequence(t, stdout); strings.Contains(got, "sqd use") || !strings.Contains(got, "acme-a hit a usage limit") {
		t.Errorf("terminalSequence = %q", got)
	}
	if r, ok, _ := s.Load("acme-a"); !ok || r.LimitedSince.IsZero() {
		t.Errorf("acme-a was not marked: %+v", r)
	}
}

func TestNotifyLimit_DoesNothingOnOtherErrorsOrSessions(t *testing.T) {
	for name, tweak := range map[string]func(machine) map[string]any{
		"other error":     func(machine) map[string]any { return stopFailure("server_error") },
		"no error":        func(machine) map[string]any { return map[string]any{"hook_event_name": "StopFailure"} },
		"default account": func(m machine) map[string]any { delete(m.env, "CLAUDE_CONFIG_DIR"); return stopFailure("rate_limit") },
		"foreign config": func(m machine) map[string]any {
			m.env["CLAUDE_CONFIG_DIR"] = m.home + "/.claude"
			return stopFailure("rate_limit")
		},
		"error not a string": func(machine) map[string]any { return map[string]any{"error": 429} },
	} {
		t.Run(name, func(t *testing.T) {
			m, s := limitMachine(t)
			code, stdout, stderr := m.main(t, NotifyLimit, tweak(m))
			if code != ExitAllow || stdout != "" || stderr != "" {
				t.Errorf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
			}
			if all, _ := s.All(); len(all) != 0 {
				t.Errorf("marked %v", all)
			}
		})
	}
}

func TestNotifyLimit_BadInputPassesSilently(t *testing.T) {
	m, _ := limitMachine(t)
	for _, in := range []string{"", "not json", strings.Repeat("x", MaxInput+1)} {
		if code, stdout, stderr := m.main(t, NotifyLimit, in); code != ExitAllow || stdout != "" || stderr != "" {
			t.Errorf("%.20q: exit %d, stdout %q, stderr %q", in, code, stdout, stderr)
		}
	}
}

func TestNotification_FitsTheTerminal(t *testing.T) {
	tests := []struct {
		env  map[string]string
		want string
	}{
		{map[string]string{"KITTY_WINDOW_ID": "1", "TERM_PROGRAM": "iTerm.app"}, "\x1b]99;;body\x1b\\"},
		{map[string]string{"TERM_PROGRAM": "ghostty"}, "\x1b]777;notify;title;body\x07"},
		{map[string]string{"TERM_PROGRAM": "WarpTerminal"}, "\x1b]777;notify;title;body\x07"},
		{map[string]string{"TERM_PROGRAM": "iTerm.app"}, "\x1b]9;body\x07"},
		{map[string]string{"TERM_PROGRAM": "WezTerm"}, "\x1b]9;body\x07"},
		{map[string]string{"WT_SESSION": "x"}, "\x1b]9;body\x07"},
		{map[string]string{"TERM_PROGRAM": "Apple_Terminal"}, "\x07"},
		{map[string]string{"TERM_PROGRAM": "tmux"}, "\x07"},
		{map[string]string{}, "\x07"},
	}
	for _, tt := range tests {
		if got := notification(func(k string) string { return tt.env[k] }, "title", "body"); got != tt.want {
			t.Errorf("%v: %q, want %q", tt.env, got, tt.want)
		}
	}
}

func TestNotification_DropsControlCharacters(t *testing.T) {
	getenv := func(k string) string { return map[string]string{"TERM_PROGRAM": "ghostty"}[k] }
	got := notification(getenv, "t\x07i", "b\x1b]52;c;x\x07\u009cody")
	if want := "\x1b]777;notify;ti;b]52;c;xody\x07"; got != want {
		t.Errorf("notification = %q, want %q", got, want)
	}
}

// A pick made with sqd use in a workspace that picks the least used account ends when that
// account hits its limit; in one that does not, it stays the user's (ADR 0063).
func TestNotifyLimit_DropsThePickOnlyWhereSquadrnPicks(t *testing.T) {
	const more = `
[workspace.auto]
dir = "~/auto"
claude = ["acme-a", "acme-b"]
pick = "least-used"
[workspace.other]
dir = "~/other"
claude = ["acme-a", "acme-b"]
pick = "least-used"
`
	setup := func(t *testing.T) (machine, string) {
		t.Helper()
		m := newMachine(t, poolProfile+more)
		m.env["SQUADRN_WORKSPACE"], m.env["CLAUDE_CONFIG_DIR"] = "acme", accountDir(m, "acme-a")
		dir := xdg.DirsFor(m.home, m.getenv).State
		if err := state.WriteSelection(dir, state.Selection{
			"acme": {"claude": "acme-a"}, "auto": {"claude": "acme-a", "codex": "x"}, "other": {"claude": "acme-b"},
		}); err != nil {
			t.Fatal(err)
		}
		return m, dir
	}
	read := func(t *testing.T, dir string) state.Selection {
		t.Helper()
		sel, err := state.ReadSelection(dir)
		if err != nil {
			t.Fatal(err)
		}
		return sel
	}

	t.Run("dropped", func(t *testing.T) {
		m, dir := setup(t)
		m.main(t, NotifyLimit, stopFailure("rate_limit"))
		sel := read(t, dir)
		if sel["acme"]["claude"] != "acme-a" || sel["auto"]["claude"] != "" || sel["auto"]["codex"] != "x" || sel["other"]["claude"] != "acme-b" {
			t.Errorf("selection = %v", sel)
		}
	})

	t.Run("another command holds the lock", func(t *testing.T) {
		m, dir := setup(t)
		release, err := state.Lock(dir, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer release()
		code, stdout, stderr := m.main(t, NotifyLimit, stopFailure("rate_limit"))
		if code != ExitAllow || sequence(t, stdout) == "" || stderr != "" {
			t.Errorf("exit %d, stdout %q, stderr %q; want the notification all the same", code, stdout, stderr)
		}
		if sel := read(t, dir); sel["auto"]["claude"] != "acme-a" {
			t.Errorf("selection = %v", sel)
		}
	})
}
