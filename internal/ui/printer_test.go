package ui

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
)

type harness struct {
	p           *Printer
	out, errOut *os.File
}

func newHarness(t *testing.T, opts Options, terminal bool) harness {
	t.Helper()
	out, errOut := tempFile(t, "out"), tempFile(t, "err")
	if opts.Getenv == nil {
		opts.Getenv = func(string) string { return "" }
	}
	if opts.Color == "" {
		opts.Color = "never"
	}
	return harness{p: newPrinter(out, errOut, opts, func(*os.File) bool { return terminal }), out: out, errOut: errOut}
}

func (h harness) stdout(t *testing.T) string { return readFile(t, h.out) }
func (h harness) stderr(t *testing.T) string { return readFile(t, h.errOut) }

func TestError_PrintsThreeParts(t *testing.T) {
	h := newHarness(t, Options{}, false)

	h.p.Error(msg.New("account.exists", map[string]string{"name": "acme-claude"}))

	want := "error: account \"acme-claude\" already exists\n" +
		"  Account names must be unique in the profile.\n" +
		"  Run: sqd account list\n"
	if got := h.stderr(t); got != want {
		t.Fatalf("stderr =\n%s\nwant\n%s", got, want)
	}
	if h.stdout(t) != "" {
		t.Fatal("an error wrote to stdout")
	}
}

func TestError_ExplanationHasNoRunLabel(t *testing.T) {
	h := newHarness(t, Options{}, false)

	h.p.Error(msg.New("state.locked", nil))

	if got := h.stderr(t); !strings.HasSuffix(got, "\n  Wait for it to finish, then run the command again.\n") || strings.Contains(got, "Run:") {
		t.Fatalf("stderr = %q", got)
	}
}

func TestError_PlainErrorIsInternalUnexpected(t *testing.T) {
	h := newHarness(t, Options{}, false)

	h.p.Error(errors.New("disk on fire"))

	if got := h.stderr(t); !strings.HasPrefix(got, "error: unexpected error: disk on fire\n  This is a bug in squadrn; attach the output of this command to a GitHub issue.\n") {
		t.Fatalf("stderr = %q", got)
	}
}

func TestError_WrapsLongReasonAt100Columns(t *testing.T) {
	h := newHarness(t, Options{}, false)

	h.p.Error(msg.New("workspace.agent_not_allowed", map[string]string{"agent": "codex", "workspace": "acme"}))

	for _, line := range strings.Split(strings.TrimSuffix(h.stderr(t), "\n"), "\n") {
		if len(line) > 100 {
			t.Errorf("line of %d characters: %q", len(line), line)
		}
		if line != strings.TrimRight(line, " ") {
			t.Errorf("trailing space: %q", line)
		}
	}
	if !strings.Contains(h.stderr(t), "\n  To run it anyway") && !strings.Contains(h.stderr(t), "set\n  SQUADRN_DISABLE=1.") {
		t.Fatalf("reason was not wrapped with the indent kept:\n%s", h.stderr(t))
	}
}

func TestError_ColorsLabelsOnly(t *testing.T) {
	h := newHarness(t, Options{Color: "always"}, false)

	h.p.Error(msg.New("account.exists", map[string]string{"name": "x"}))

	got := h.stderr(t)
	for _, want := range []string{"\x1b[31merror:\x1b[0m ", "\x1b[2mRun:\x1b[0m ", "\x1b[96msqd account list\x1b[0m"} {
		if !strings.Contains(got, want) {
			t.Errorf("stderr %q lacks %q", got, want)
		}
	}
}

// Machine mode: exactly one JSON object on stdout, nothing on stderr, errors inside it.
func TestError_JSONModeWritesEnvelope(t *testing.T) {
	h := newHarness(t, Options{JSON: true, Command: "doctor"}, false)

	h.p.Error(msg.New("state.locked", nil))

	if h.stderr(t) != "" {
		t.Fatalf("stderr = %q, want empty in JSON mode", h.stderr(t))
	}
	var env map[string]any
	if err := json.Unmarshal([]byte(h.stdout(t)), &env); err != nil {
		t.Fatalf("stdout is not one JSON object: %v\n%s", err, h.stdout(t))
	}
	if env["ok"] != false || env["command"] != "doctor" || env["data"] != nil {
		t.Fatalf("envelope = %v", env)
	}
	errs := env["errors"].([]any)
	first := errs[0].(map[string]any)
	if first["code"] != "state.locked" || first["message"] != "another squadrn command is changing this machine" {
		t.Fatalf("errors[0] = %v", first)
	}
}

func TestJSON_SuccessEnvelope(t *testing.T) {
	h := newHarness(t, Options{JSON: true}, false)

	if err := h.p.JSON("version", map[string]string{"version": "1.0.0"}, nil); err != nil {
		t.Fatal(err)
	}

	want := "{\n  \"schema_version\": 1,\n  \"command\": \"version\",\n  \"ok\": true,\n  \"data\": {\n    \"version\": \"1.0.0\"\n  },\n  \"errors\": []\n}\n"
	if got := h.stdout(t); got != want {
		t.Fatalf("stdout =\n%s\nwant\n%s", got, want)
	}
}

func TestStatus_AlignsColumns(t *testing.T) {
	h := newHarness(t, Options{}, false)

	h.p.Status("ok", "git", "found 2.47.1")
	h.p.Status("warn", "codex", "version 0.175.0")
	h.p.Status("fail", "secret", "pass:openai/acme-ci not found")

	want := "  ok    git     found 2.47.1\n" +
		"  warn  codex   version 0.175.0\n" +
		"  fail  secret  pass:openai/acme-ci not found\n"
	if got := h.stdout(t); got != want {
		t.Fatalf("stdout =\n%q\nwant\n%q", got, want)
	}
}

func TestStatus_QuietKeepsFailuresOnly(t *testing.T) {
	h := newHarness(t, Options{Quiet: true}, false)

	h.p.Status("ok", "git", "found")
	h.p.Status("fail", "git", "missing")

	if got := h.stdout(t); got != "  fail  git     missing\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func TestStatus_JSONModePrintsNothing(t *testing.T) {
	h := newHarness(t, Options{JSON: true}, false)

	h.p.Status("fail", "git", "missing")

	if h.stdout(t) != "" || h.stderr(t) != "" {
		t.Fatal("Status wrote in JSON mode")
	}
}

func TestPlan_GroupsByAccountWithSummary(t *testing.T) {
	h := newHarness(t, Options{Home: "/home/you"}, false)
	acct := "/home/you/.local/share/squadrn/accounts/claude/acme-claude/"
	pl := state.Plan{
		{Action: state.ActionModify, Path: acct + "settings.json", Keys: []state.Key{{Name: `permissions.deny["Read(.env*)"]`}}, Account: "acme-claude"},
		{Action: state.ActionCreate, Path: acct + "agents/Explore.md", Account: "acme-claude"},
		{Action: state.ActionCreate, Path: "/home/you/.local/share/squadrn/workspaces/acme/settings.json", Account: "acme-claude", Workspace: "acme"},
		{Action: state.ActionCreate, Path: "/home/you/.local/share/squadrn/shims/claude"},
	}

	h.p.Plan(pl)

	want := "Plan for this machine\n" +
		"  + ~/.local/share/squadrn/shims/claude\n" +
		"Plan for account acme-claude\n" +
		"  + ~/.local/share/squadrn/accounts/claude/acme-claude/agents/Explore.md\n" +
		"  ~ ~/.local/share/squadrn/accounts/claude/acme-claude/settings.json  (permissions.deny)\n" +
		"Plan for workspace acme\n" +
		"  + ~/.local/share/squadrn/workspaces/acme/settings.json\n" +
		"\n" +
		"3 to create, 1 to modify\n"
	if got := h.stdout(t); got != want {
		t.Fatalf("stdout =\n%s\nwant\n%s", got, want)
	}
}

func TestPlan_EmptyPrintsNothingToChange(t *testing.T) {
	h := newHarness(t, Options{}, false)

	h.p.Plan(nil)

	if got := h.stdout(t); got != "Nothing to change.\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func TestPlan_ColorsSymbols(t *testing.T) {
	h := newHarness(t, Options{Color: "always"}, false)

	h.p.Plan(state.Plan{{Action: state.ActionDelete, Path: "/x", Account: "a"}})

	got := h.stdout(t)
	if !strings.Contains(got, "\x1b[1mPlan for account a\x1b[0m") || !strings.Contains(got, "\x1b[31m-\x1b[0m /x") {
		t.Fatalf("stdout = %q", got)
	}
}

func TestPlan_HiddenInQuietAndJSONModes(t *testing.T) {
	for _, opts := range []Options{{Quiet: true}, {JSON: true}} {
		h := newHarness(t, opts, false)
		h.p.Plan(state.Plan{{Action: state.ActionCreate, Path: "/x"}})
		if h.stdout(t) != "" {
			t.Fatalf("Plan printed with %+v", opts)
		}
	}
}

func tempFile(t *testing.T, name string) *os.File {
	t.Helper()
	f, err := os.Create(filepath.Join(t.TempDir(), name))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

func readFile(t *testing.T, f *os.File) string {
	t.Helper()
	b, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestError_ColorsOnlyTheCommandOfTheRunLine(t *testing.T) {
	h := newHarness(t, Options{Color: "always"}, false)

	h.p.Error(msg.New("agent.version_untested", map[string]string{"agent": "claude", "version": "9", "min": "1", "max": "2", "ceiling": "3"}))

	if want := "\x1b[2mRun:\x1b[0m \x1b[96msqd sync --force\x1b[0m\n"; !strings.HasSuffix(h.stderr(t), want) {
		t.Fatalf("stderr = %q, want suffix %q", h.stderr(t), want)
	}
}

// Values from profiles and file systems cannot forge lines or send terminal escapes.
func TestOutput_EscapesControlCharacters(t *testing.T) {
	h := newHarness(t, Options{}, false)
	evil := "x\nerror: fake\x1b[2J"

	h.p.Error(msg.New("account.exists", map[string]string{"name": evil}))
	h.p.Status("ok", evil, evil)
	h.p.Plan(state.Plan{{Action: state.ActionCreate, Path: "/" + evil, Keys: []state.Key{{Name: evil}}, Account: evil}})

	for _, out := range []string{h.stderr(t), h.stdout(t)} {
		if strings.Contains(out, "\x1b") || strings.Contains(out, "\nerror: fake") {
			t.Fatalf("raw control characters in output:\n%q", out)
		}
	}
	if !strings.Contains(h.stdout(t), `/x\nerror: fake\x1b[2J  (x\nerror: fake\x1b[2J)`) {
		t.Fatalf("stdout = %q", h.stdout(t))
	}
}

func TestWrap_CountsRunesNotBytes(t *testing.T) {
	got := wrap("ééééé ééééé", 11)

	if len(got) != 1 {
		t.Fatalf("wrap() = %q, want one line of 11 runes", got)
	}
}

// A long area widens the column for every line, and a long message or note wraps under
// itself at the terminal width; a command stays whole so it can be copied (ADR 0042).
func TestStatus_AlignsLongAreasAndWraps(t *testing.T) {
	h := newHarness(t, Options{}, false)
	h.p.outWidth = 60

	h.p.AlignAreas([]string{"git", "completion"})
	h.p.Status("ok", "git", "found 2.47.1")
	h.p.Status("fail", "completion", "tab completion is off; sqd init adds it to ~/.zshrc and more words")
	h.p.Fix("fail", msg.New("state.core_missing", map[string]string{"version": "1.0.0"}))
	h.p.Fix("fail", msg.New("shim.not_first", map[string]string{"agent": "claude", "path": "~/.local/bin/claude", "dir": "~/.local/share/squadrn/shims"}))

	want := "  ok    git        found 2.47.1\n" +
		"  fail  completion tab completion is off; sqd init adds it\n" +
		"                   to ~/.zshrc and more words\n" +
		"                   state.core_missing  Run: sqd sync\n" +
		"                   shim.not_first\n" +
		"                     Open a new shell after sqd init, or put\n" +
		"                     ~/.local/share/squadrn/shims first on\n" +
		"                     PATH in your shell's startup file.\n"
	if got := h.stdout(t); got != want {
		t.Fatalf("stdout =\n%s\nwant\n%s", got, want)
	}
}

// Headings are bold when stdout has color, and plain text without it.
func TestHeading_BoldWithColor(t *testing.T) {
	plain := newHarness(t, Options{}, false)
	plain.p.Heading("workspace acme")
	colored := newHarness(t, Options{Color: "always"}, false)
	colored.p.Heading("workspace acme")
	if plain.stdout(t) != "workspace acme\n" || colored.stdout(t) != "\x1b[1mworkspace acme\x1b[0m\n" {
		t.Fatalf("plain %q, colored %q", plain.stdout(t), colored.stdout(t))
	}
}
