package ui

import (
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

func TestWarn_PrintsThreePartsUnderTheWarningLabel(t *testing.T) {
	h := newHarness(t, Options{}, false)

	h.p.Warn(msg.New("state.locked", nil))

	want := "warning: another squadrn command is changing this machine\n" +
		"  Only one command that writes files can run at a time.\n" +
		"  Wait for it to finish, then run the command again.\n"
	if h.stderr(t) != want || h.stdout(t) != "" {
		t.Fatalf("stderr = %q, stdout = %q", h.stderr(t), h.stdout(t))
	}
}

func TestWarn_ColorsTheLabelYellow(t *testing.T) {
	h := newHarness(t, Options{Color: "always"}, false)

	h.p.Warn(msg.New("state.locked", nil))

	if !strings.HasPrefix(h.stderr(t), "\x1b[33mwarning:\x1b[0m another") {
		t.Fatalf("stderr = %q", h.stderr(t))
	}
}

func TestNext_PrintsTheCommandOnStdout(t *testing.T) {
	h := newHarness(t, Options{Color: "always"}, false)

	h.p.Next("sqd sync\x1b[2J")

	if want := "\x1b[2mNext:\x1b[0m \x1b[96msqd sync\\x1b[2J\x1b[0m\n"; h.stdout(t) != want {
		t.Fatalf("stdout = %q, want %q", h.stdout(t), want)
	}
}

func TestNextSteps_OneIsNextSeveralAreNumbered(t *testing.T) {
	one := newHarness(t, Options{}, false)
	one.p.NextSteps([]string{"sqd sync"})
	many := newHarness(t, Options{}, false)
	many.p.NextSteps([]string{"sqd account login acme", "sqd sync"})
	quiet := newHarness(t, Options{Quiet: true}, false)
	quiet.p.NextSteps([]string{"sqd sync"})

	if got := one.stdout(t); got != "Next: sqd sync\n" {
		t.Errorf("one = %q", got)
	}
	if got, want := many.stdout(t), "Next steps:\n  1. sqd account login acme\n  2. sqd sync\n"; got != want {
		t.Errorf("many = %q, want %q", got, want)
	}
	if got := quiet.stdout(t); got != "" {
		t.Errorf("quiet = %q", got)
	}
}

func TestFix_PrintsTheCodeAndTheCommandUnderTheStatusLine(t *testing.T) {
	h := newHarness(t, Options{}, false)

	h.p.Status("fail", "codex", "acme-codex is not signed in")
	h.p.Fix("fail", msg.New("auth.signed_out", map[string]string{"account": "acme-codex"}))
	h.p.Fix("warn", msg.New("state.locked", nil))

	want := "  fail  codex   acme-codex is not signed in\n" +
		"                auth.signed_out  Run: sqd account login acme-codex\n" +
		"                state.locked  Wait for it to finish, then run the command again.\n"
	if got := h.stdout(t); got != want {
		t.Fatalf("stdout = %q, want %q", got, want)
	}
}

func TestFix_QuietKeepsFailuresOnly(t *testing.T) {
	h := newHarness(t, Options{Quiet: true}, false)

	h.p.Fix("warn", msg.New("state.locked", nil))
	h.p.Fix("fail", msg.New("state.locked", nil))

	if got := h.stdout(t); strings.Count(got, "\n") != 1 {
		t.Fatalf("stdout = %q, want the failure only", got)
	}
}

func TestTable_AlignsColumnsAndEscapesCells(t *testing.T) {
	h := newHarness(t, Options{}, false)

	h.p.Table([]string{"NAME", "AGENT", "DIR"}, [][]string{
		{"acme", "claude", "~/work/acme"},
		{"pérsonal\t", "codex", "~/code"},
		{"short"},
	})

	want := "NAME        AGENT   DIR\n" +
		"acme        claude  ~/work/acme\n" +
		"pérsonal\\t  codex   ~/code\n" +
		"short\n"
	if got := h.stdout(t); got != want {
		t.Fatalf("stdout =\n%q\nwant\n%q", got, want)
	}
}

func TestPath_AbbreviatesHomeWithoutEscaping(t *testing.T) {
	h := newHarness(t, Options{Home: "/home/me"}, false)

	if got := h.p.Path("/home/me/a\tb"); got != "~/a\tb" {
		t.Fatalf("Path() = %q", got)
	}
}

func TestHelpAndBrand(t *testing.T) {
	plain := newHarness(t, Options{Quiet: true, JSON: true}, false)
	plain.p.Help(plain.p.Brand("sqd") + " help\n")
	colored := newHarness(t, Options{Color: "always"}, false)

	if plain.stdout(t) != "sqd help\n" || colored.p.Brand("sqd") != "\x1b[96msqd\x1b[0m" {
		t.Fatalf("stdout = %q, brand = %q", plain.stdout(t), colored.p.Brand("sqd"))
	}
}

// In JSON, quiet and verbose-less modes the primitives keep stdout to the one JSON object.
func TestPrimitives_SilentInMachineModes(t *testing.T) {
	for _, opts := range []Options{{JSON: true}, {Quiet: true}} {
		h := newHarness(t, opts, true)

		h.p.Warn(msg.New("state.locked", nil))
		h.p.Next("sqd sync")
		h.p.Progress("working")()
		if opts.JSON {
			h.p.Table([]string{"A"}, [][]string{{"b"}})
		}

		if h.stdout(t) != "" || h.stderr(t) != "" {
			t.Errorf("%+v: stdout = %q, stderr = %q", opts, h.stdout(t), h.stderr(t))
		}
	}
}

func TestProgress_IsErasedAroundOtherOutputAndAtTheEnd(t *testing.T) {
	h := newHarness(t, Options{}, true)

	done := h.p.Progress("checking\naccounts")
	h.p.Status("ok", "profile", "valid")
	done()

	wantErr := "checking\\naccounts" + eraseLine + "checking\\naccounts" + eraseLine
	if h.stderr(t) != wantErr {
		t.Fatalf("stderr = %q, want %q", h.stderr(t), wantErr)
	}
	if h.stdout(t) != "  ok    profile valid\n" {
		t.Fatalf("stdout = %q", h.stdout(t))
	}
}

func TestProgress_NotOnAPipe(t *testing.T) {
	h := newHarness(t, Options{}, false)

	h.p.Progress("checking")()

	if h.stderr(t) != "" {
		t.Fatalf("stderr = %q", h.stderr(t))
	}
}

func TestProgress_TruncatedToTheWidth(t *testing.T) {
	h := newHarness(t, Options{}, true)
	h.p.width = 6

	h.p.Progress("ééééééé")()

	if want := "ééééé" + eraseLine; h.stderr(t) != want {
		t.Fatalf("stderr = %q, want %q", h.stderr(t), want)
	}
}

func TestErr_KeepsTheFirstFailedWrite(t *testing.T) {
	h := newHarness(t, Options{}, false)
	if h.p.Err() != nil {
		t.Fatal("Err() before any write")
	}
	if err := h.out.Close(); err != nil {
		t.Fatal(err)
	}
	if err := h.errOut.Close(); err != nil {
		t.Fatal(err)
	}

	h.p.Next("sqd sync")
	h.p.Warn(msg.New("state.locked", nil))

	var e *msg.Error
	if err := h.p.Err(); !errors.As(err, &e) || e.Code != "state.io_failed" ||
		!strings.HasPrefix(e.Error(), "could not write standard output: ") {
		t.Fatalf("Err() = %v, want the stdout write", err)
	}
}

func TestErr_NamesStandardError(t *testing.T) {
	h := newHarness(t, Options{}, false)
	if err := h.errOut.Close(); err != nil {
		t.Fatal(err)
	}

	h.p.Error(errors.New("boom"))

	if err := h.p.Err(); err == nil || !strings.HasPrefix(err.Error(), "could not write standard error: ") {
		t.Fatalf("Err() = %v", err)
	}
}

// Lines written from several goroutines never interleave inside a line.
func TestPrinter_ConcurrentLinesStayWhole(t *testing.T) {
	h := newHarness(t, Options{}, true)
	done := h.p.Progress("working")
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() { h.p.Status("ok", "area", strings.Repeat("x", 80)) })
	}
	wg.Wait()
	done()

	for _, line := range strings.Split(strings.TrimSuffix(h.stdout(t), "\n"), "\n") {
		if line != "  ok    area    "+strings.Repeat("x", 80) {
			t.Fatalf("broken line %q", line)
		}
	}
}

func TestJSON_SplitsHintAndNote(t *testing.T) {
	tests := []struct {
		name       string
		err        *msg.Error
		hint, note string
	}{
		{"command only", msg.New("state.core_missing", map[string]string{"version": "1.0.0"}), "sqd sync", ""},
		{"note only", msg.New("state.locked", nil), "", "Wait for it to finish, then run the command again."},
		{"internal error", msg.New("internal.unexpected", map[string]string{"summary": "x"}), "sqd doctor --json", ""},
		{"unknown code", msg.New("made.up", nil), "sqd doctor --json", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t, Options{JSON: true}, false)

			if err := h.p.JSON("doctor", nil, []*msg.Error{tt.err}); err != nil {
				t.Fatal(err)
			}

			var env struct {
				Errors []map[string]string `json:"errors"`
			}
			if err := json.Unmarshal([]byte(h.stdout(t)), &env); err != nil {
				t.Fatal(err)
			}
			got := env.Errors[0]
			if got["hint"] != tt.hint || got["note"] != tt.note {
				t.Fatalf("hint = %q, note = %q, want %q, %q", got["hint"], got["note"], tt.hint, tt.note)
			}
		})
	}
}

// A code missing from the catalog is a bug; JSON reports it as internal.unexpected, the code
// its message already uses, so scripts only ever see catalog codes.
func TestJSON_UnknownCodeIsInternalUnexpected(t *testing.T) {
	h := newHarness(t, Options{JSON: true}, false)

	if err := h.p.JSON("doctor", nil, []*msg.Error{msg.New("made.up", nil)}); err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(h.stdout(t), `"code": "internal.unexpected"`) ||
		!strings.Contains(h.stdout(t), `"message": "unexpected error: made.up"`) {
		t.Fatalf("stdout = %s", h.stdout(t))
	}
}

func TestJSON_WriteFailureIsIOFailed(t *testing.T) {
	h := newHarness(t, Options{JSON: true}, false)
	if err := h.out.Close(); err != nil {
		t.Fatal(err)
	}

	err := h.p.JSON("version", nil, nil)

	var e *msg.Error
	if !errors.As(err, &e) || e.Code != "state.io_failed" || !errors.Is(h.p.Err(), err) {
		t.Fatalf("JSON() = %v, Err() = %v", err, h.p.Err())
	}
}

// The problems an error counts come before it in text, and in its JSON as problems; an error
// without any has no problems key.
func TestError_ListsProblems(t *testing.T) {
	e := msg.New("profile.invalid", map[string]string{"count": "1"})
	e.Problems = []msg.Problem{{Path: "account.x.plan", Message: "must be pro\nor max"}}

	h := newHarness(t, Options{}, false)
	h.p.Error(e)
	if got := h.stderr(t); !strings.HasPrefix(got, "  account.x.plan: must be pro\\nor max\nerror: profile has 1 problem\n") {
		t.Fatalf("stderr = %q", got)
	}

	j := newHarness(t, Options{JSON: true}, false)
	j.p.Error(e)
	var env struct {
		Errors []struct {
			Problems []map[string]string `json:"problems"`
		} `json:"errors"`
	}
	if err := json.Unmarshal([]byte(j.stdout(t)), &env); err != nil || len(env.Errors) != 1 {
		t.Fatalf("stdout = %q, %v", j.stdout(t), err)
	}
	if p := env.Errors[0].Problems; len(p) != 1 || p[0]["path"] != "account.x.plan" || p[0]["message"] != "must be pro\nor max" {
		t.Fatalf("problems = %v", p)
	}

	k := newHarness(t, Options{JSON: true}, false)
	k.p.Error(msg.New("state.locked", nil))
	if strings.Contains(k.stdout(t), "problems") {
		t.Fatalf("an error without problems has the key: %s", k.stdout(t))
	}
}

// The brand color is neon cyan in the finest form the terminal says it shows (ADR 0042).
func TestBrandStyle_FollowsTerminalDepth(t *testing.T) {
	for _, tc := range []struct {
		env  map[string]string
		want style
	}{
		{map[string]string{"COLORTERM": "truecolor", "TERM": "xterm-256color"}, brandTrue},
		{map[string]string{"COLORTERM": "24bit"}, brandTrue},
		{map[string]string{"TERM": "xterm-256color"}, brand256},
		{map[string]string{"TERM": "screen-256color", "COLORTERM": "yes"}, brand256},
		{map[string]string{"TERM": "xterm"}, brandBright},
		{map[string]string{}, brandBright},
	} {
		if got := brandStyle(func(k string) string { return tc.env[k] }); got != tc.want {
			t.Errorf("brandStyle(%v) = %q, want %q", tc.env, got, tc.want)
		}
	}
}
