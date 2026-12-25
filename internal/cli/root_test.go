package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
	"github.com/hoangthaininh/squadrn-cli/internal/ui"
)

func TestExecute_MapsOutcomesToExitCodes(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{name: "no arguments prints help", args: nil, wantCode: 0, wantStdout: "Usage:"},
		{name: "version", args: []string{"version"}, wantCode: 0, wantStdout: "squadrn "},
		{name: "unknown command", args: []string{"wokspace"}, wantCode: exitUsage, wantStderr: `unknown command "wokspace"`},
		{name: "suggests nearest command", args: []string{"vrsion"}, wantCode: exitUsage, wantStderr: `Did you mean "version"?`},
		{name: "unknown flag", args: []string{"--nope"}, wantCode: exitUsage, wantStderr: "error: unknown flag --nope\n  Check the flags for this command.\n"},
		{name: "unknown shorthand", args: []string{"-z"}, wantCode: exitUsage, wantStderr: "error: unknown flag -z\n"},
		{name: "-v prints the version", args: []string{"-v"}, wantCode: exitOK, wantStdout: "squadrn "},
		{name: "unknown shorthand in a group", args: []string{"-hx"}, wantCode: exitUsage, wantStderr: "error: unknown flag -x\n"},
		{name: "unknown multibyte shorthand", args: []string{"-é"}, wantCode: exitUsage, wantStderr: "error: unknown flag -é\n"},
		{name: "flag needs a value", args: []string{"--color"}, wantCode: exitUsage, wantStderr: "error: flag --color needs a value\n"},
		{name: "bad bool value", args: []string{"--no-color=maybe"}, wantCode: exitUsage, wantStderr: "error: invalid value \"maybe\" for --no-color\n  Use true or false.\n"},
		{name: "version rejects arguments", args: []string{"version", "extra"}, wantCode: exitUsage, wantStderr: "error: unexpected argument \"extra\"\n  Check the arguments this command takes.\n  Run: sqd version --help\n"},
		{name: "unknown flag on a subcommand", args: []string{"version", "--nope"}, wantCode: exitUsage, wantStderr: "error: unknown flag --nope\n  Check the flags for this command.\n  Run: sqd version --help\n"},
		{name: "unknown command without a near name", args: []string{"zzzzzz"}, wantCode: exitUsage, wantStderr: "error: unknown command \"zzzzzz\"\n  Check the list of commands in the help.\n"},
		{name: "after -- nothing is a command", args: []string{"--", "version"}, wantCode: exitUsage, wantStderr: "error: unexpected argument \"version\"\n  Check the arguments this command takes.\n"},
		{name: "empty argument gets no suggestion", args: []string{""}, wantCode: exitUsage, wantStderr: "error: unknown command \"\"\n  Check the list of commands in the help.\n"},
		{name: "control characters are escaped", args: []string{"x\nerror: fake\x1b[2J"}, wantCode: exitUsage, wantStderr: "error: unknown command \"x\\nerror: fake\\x1b[2J\"\n"},
		{name: "help for a command", args: []string{"help", "version"}, wantCode: 0, wantStdout: "sqd version [flags]"},
		{name: "unknown help topic", args: []string{"help", "vrsion"}, wantCode: exitUsage, wantStderr: `unknown command "vrsion"`},
		{name: "unknown help topic suggests", args: []string{"help", "vrsion"}, wantCode: exitUsage, wantStderr: `Did you mean "version"?`},
		{name: "unknown help topic without a near name", args: []string{"help", "zzzzzz"}, wantCode: exitUsage, wantStderr: "Check the list of commands in the help."},
		{name: "unknown help subtopic", args: []string{"help", "version", "extra"}, wantCode: exitUsage, wantStderr: `unexpected argument "extra"`},
		{name: "suggests help", args: []string{"hlep"}, wantCode: exitUsage, wantStderr: `Did you mean "help"?`},
		{name: "suggests help for a prefix", args: []string{"h"}, wantCode: exitUsage, wantStderr: `Did you mean "help"?`},
		{name: "suggests help for another case", args: []string{"HELP"}, wantCode: exitUsage, wantStderr: `Did you mean "help"?`},
		{name: "suggests help over self for a typo", args: []string{"helo"}, wantCode: exitUsage, wantStderr: `Did you mean "help"?`},
		{name: "suggests help over self for a short typo", args: []string{"hel"}, wantCode: exitUsage, wantStderr: `Did you mean "help"?`},
		{name: "suggests self", args: []string{"slef"}, wantCode: exitUsage, wantStderr: `Did you mean "self"?`},
		{name: "far from help gets no suggestion", args: []string{"hxyz"}, wantCode: exitUsage, wantStderr: "Check the list of commands in the help."},
		{name: "cobra completion command answers", args: []string{"__complete", "vers"}, wantCode: 0, wantStdout: "version\t"},
		{name: "a typo runs the corrected command", args: []string{"acount", "list"}, wantCode: exitUsage, wantStderr: "  Did you mean \"account\"?\n  Run: sqd account list\n"},
		{name: "a typo of a subcommand runs the corrected command", args: []string{"account", "lst"}, wantCode: exitUsage, wantStderr: "  Run: sqd account list\n"},
		{name: "unknown flag suggests the nearest", args: []string{"version", "--jsno"}, wantCode: exitUsage, wantStderr: "error: unknown flag --jsno\n  Did you mean \"--json\"?\n  Run: sqd version --json\n"},
		{name: "unknown flag with a value suggests the nearest", args: []string{"--colr=never", "version"}, wantCode: exitUsage, wantStderr: "  Run: sqd --color=never version\n"},
		{name: "completion needs a shell", args: []string{"completion"}, wantCode: exitUsage, wantStderr: "error: missing shell name\n  Use bash, zsh or fish.\n"},
		{name: "completion suggests a shell", args: []string{"completion", "zhs"}, wantCode: exitUsage, wantStderr: "  Did you mean \"zsh\"?\n  Run: sqd completion zsh\n"},
		{name: "completion for fish", args: []string{"completion", "fish"}, wantCode: 0, wantStdout: "complete -c sqd"},
		{name: "completion for zsh", args: []string{"completion", "zsh"}, wantCode: 0, wantStdout: "#compdef sqd"},
		{name: "completion for bash", args: []string{"completion", "bash"}, wantCode: 0, wantStdout: "__start_sqd"},
		{name: "help output names the docs root", args: []string{"help", "version"}, wantCode: 0, wantStdout: "Docs: https://github.com/hoangthaininh/squadrn-cli/tree/main/docs/reference\n"},
		{name: "exclusive flags are a usage error", args: []string{"init", "--profile", "x", "--template"}, wantCode: exitUsage, wantStderr: "error: --profile and --template cannot be used together\n  Use only one of them.\n  Run: sqd init --help\n"},
		{name: "render-plugin takes no argument", args: []string{"internal", "render-plugin", "extra", "--out", "x"}, wantCode: exitUsage, wantStderr: "error: unexpected argument \"extra\"\n"},
		{name: "a typo with --help is still a typo", args: []string{"wokspace", "--help"}, wantCode: exitUsage, wantStderr: "error: unknown command \"wokspace\"\n  Did you mean \"workspace\"?\n"},
		{name: "a typo of a subcommand with --help", args: []string{"account", "lst", "--help"}, wantCode: exitUsage, wantStderr: "Did you mean \"list\"?"},
		{name: "a flag error after --json is JSON", args: []string{"version", "--json", "--nope"}, wantCode: exitUsage, wantStdout: "\"code\": \"usage.invalid\""},
		{name: "a flag error before --json is JSON", args: []string{"version", "--nope", "--json"}, wantCode: exitUsage, wantStdout: "\"message\": \"unknown flag --nope\""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, stderr := tempFile(t, "stdout"), tempFile(t, "stderr")

			code := Execute(tt.args, nil, stdout, stderr, noEnv)

			if code != tt.wantCode {
				t.Errorf("Execute() = %d, want %d", code, tt.wantCode)
			}
			if out := readFile(t, stdout); !strings.Contains(out, tt.wantStdout) {
				t.Errorf("stdout = %q, want it to contain %q", out, tt.wantStdout)
			}
			if errOut := readFile(t, stderr); !strings.Contains(errOut, tt.wantStderr) {
				t.Errorf("stderr = %q, want it to contain %q", errOut, tt.wantStderr)
			}
		})
	}
}

// A no at a question is a failed command, exit 1; 130 stays for Ctrl+C.
func TestExit_DeclinedIsOne(t *testing.T) {
	stdout, stderr := tempFile(t, "stdout"), tempFile(t, "stderr")
	a := &app{stdout: stdout, stderr: stderr, getenv: noEnv}

	code := a.exit(fmt.Errorf("asking: %w", ui.ErrDeclined), state.Writes())

	if code != exitError || readFile(t, stderr) != "Cancelled; nothing was changed.\n" {
		t.Fatalf("exit = %d, stderr = %q", code, readFile(t, stderr))
	}
}

func TestExecute_WriteFailureExitsWithError(t *testing.T) {
	stdout, stderr := tempFile(t, "stdout"), tempFile(t, "stderr")
	if err := stdout.Close(); err != nil {
		t.Fatal(err)
	}

	code := Execute([]string{"version"}, nil, stdout, stderr, noEnv)

	if code != exitError {
		t.Fatalf("Execute(version) with a closed stdout = %d, want %d", code, exitError)
	}
	want := "error: could not write standard output: file already closed\n" +
		"  squadrn stopped there; nothing was changed.\n" +
		"  Fix the cause above, then run the command again.\n"
	if errOut := readFile(t, stderr); errOut != want {
		t.Fatalf("stderr = %q, want %q", errOut, want)
	}
}

// The last of --color and --no-color wins, as for any repeated flag.
func TestExecute_LastColorFlagWins(t *testing.T) {
	tests := []struct {
		args  []string
		color bool
	}{
		{[]string{"--no-color", "--color", "always", "vrsion"}, true},
		{[]string{"--color", "always", "--no-color", "vrsion"}, false},
		{[]string{"--color", "always", "--no-color=false", "vrsion"}, true},
	}
	for _, tt := range tests {
		stdout, stderr := tempFile(t, "stdout"), tempFile(t, "stderr")

		Execute(tt.args, nil, stdout, stderr, noEnv)

		if got := strings.Contains(readFile(t, stderr), "\x1b["); got != tt.color {
			t.Errorf("%v: colored = %v, want %v", tt.args, got, tt.color)
		}
	}
}

// "Cancelled; nothing was changed." is printed only when nothing was written.
func TestExit_CancelledSaysNothingChangedOnlyWhenTrue(t *testing.T) {
	for _, tt := range []struct {
		name    string
		written bool
		want    string
	}{
		{"before any write", false, "Cancelled; nothing was changed.\n"},
		{"after a write", true, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			stdout, stderr := tempFile(t, "stdout"), tempFile(t, "stderr")
			a := &app{stdout: stdout, stderr: stderr, getenv: noEnv, color: "never"}
			writes := state.Writes()
			if tt.written {
				writes--
			}

			code := a.exit(fmt.Errorf("asking: %w", ui.ErrCancelled), writes)

			if code != exitInterrupted || readFile(t, stderr) != tt.want || readFile(t, stdout) != "" {
				t.Fatalf("exit() = %d, stderr %q", code, readFile(t, stderr))
			}
		})
	}
}

// Errors raised before any run hook still name their command in the Run: line.
func TestExecute_ArgumentErrorNamesItsCommand(t *testing.T) {
	stdout, stderr := tempFile(t, "stdout"), tempFile(t, "stderr")
	a := &app{stdin: nil, stdout: stdout, stderr: stderr, getenv: noEnv}
	root := a.newRootCmd()
	root.SetArgs([]string{"version", "extra"})
	cmd, err := root.ExecuteC()
	a.command = commandPath(cmd)

	a.exit(err, state.Writes())

	if !strings.Contains(readFile(t, stderr), "Run: sqd version --help") || a.p == nil {
		t.Fatalf("stderr = %q", readFile(t, stderr))
	}
}

func TestFlagError_UnknownKindIsStillUsage(t *testing.T) {
	err := flagError(&cobra.Command{Use: "sqd"}, errors.New("new pflag error"))

	var e *msg.Error
	if !errors.As(err, &e) || e.Code != "usage.invalid" || e.Error() != "the flags could not be read" {
		t.Fatalf("flagError() = %v", err)
	}
}

func TestExecute_HelpWriteFailureExitsWithError(t *testing.T) {
	stdout, stderr := tempFile(t, "stdout"), tempFile(t, "stderr")
	if err := stdout.Close(); err != nil {
		t.Fatal(err)
	}

	if code := Execute([]string{"--help"}, nil, stdout, stderr, noEnv); code != exitError {
		t.Fatalf("Execute(--help) with a closed stdout = %d, want %d", code, exitError)
	}
	if errOut := readFile(t, stderr); !strings.HasPrefix(errOut, "error: could not write standard output: ") {
		t.Fatalf("stderr = %q", errOut)
	}
}

// The Run: line of a confirmation repeats the command as typed, quoted for a shell, plus
// --yes before any "--".
func TestRetryLine_KeepsArgumentsAndFlags(t *testing.T) {
	for _, tt := range []struct {
		args []string
		want string
	}{
		{[]string{"account", "purge", "old-claude"}, "account purge old-claude --yes"},
		{[]string{"sync", "-w", "acme", "--quiet"}, "sync -w acme --quiet --yes"},
		{[]string{"account", "purge", "it's"}, `account purge 'it'\''s' --yes`},
		{[]string{"run", "claude", "--", "-p", "x y"}, "run claude --yes -- -p 'x y'"},
	} {
		if got := retryLine(tt.args); got != tt.want {
			t.Errorf("retryLine(%q) = %q, want %q", tt.args, got, tt.want)
		}
	}
}

func TestExecute_ConfirmationHintRepeatsTheCommand(t *testing.T) {
	stdout, stderr := tempFile(t, "stdout"), tempFile(t, "stderr")
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".local", "share", "squadrn", "core"), 0o700); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"HOME": home}

	code := Execute([]string{"self", "uninstall", "--purge"}, nil, stdout, stderr, func(k string) string { return env[k] })

	errOut := readFile(t, stderr)
	if code != exitUsage || !strings.Contains(errOut, "  Run: sqd self uninstall --purge --yes\n") {
		t.Fatalf("Execute() = %d, stderr = %q", code, errOut)
	}
}

// The help lines up example descriptions itself; a command without one keeps its line.
func TestAlignExamples(t *testing.T) {
	got := alignExamples("sqd a  First\nsqd longer command\nsqd bb   Second")
	want := []string{"sqd a   First", "sqd longer command", "sqd bb  Second"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("alignExamples() = %q, want %q", got, want)
	}
}

func TestHelp_HidesStatusline(t *testing.T) {
	stdout, stderr := tempFile(t, "stdout"), tempFile(t, "stderr")

	if code := Execute([]string{"--help"}, nil, stdout, stderr, noEnv); code != 0 {
		t.Fatalf("Execute(--help) = %d", code)
	}
	if out := readFile(t, stdout); strings.Contains(out, "statusline") {
		t.Fatalf("the root help lists statusline:\n%s", out)
	}
	if code := Execute([]string{"statusline", "--help"}, nil, tempFile(t, "o"), tempFile(t, "e"), noEnv); code != 0 {
		t.Fatalf("statusline --help = %d", code)
	}
}

func TestLevenshtein(t *testing.T) {
	for _, tt := range []struct {
		a, b string
		want int
	}{
		{"", "", 0}, {"help", "help", 0}, {"", "help", 4}, {"hlep", "help", 2},
		{"helpp", "help", 1}, {"kitten", "sitting", 3}, {"é", "e", 1},
	} {
		if got := levenshtein(tt.a, tt.b); got != tt.want {
			t.Errorf("levenshtein(%q, %q) = %d, want %d", tt.a, tt.b, got, tt.want)
		}
	}
}

const exitUsage = 2

func noEnv(string) string { return "" }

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

// Every --help fits a classic 80-column terminal, so no line wraps in the middle of a flag.
func TestHelp_FitsEightyColumns(t *testing.T) {
	a := &app{getenv: noEnv}
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		if !c.IsAvailableCommand() && c.HasParent() {
			return
		}
		stdout, stderr := tempFile(t, "stdout"), tempFile(t, "stderr")
		args := append(strings.Fields(commandPath(c)), "--help")
		if code := Execute(args, nil, stdout, stderr, noEnv); code != 0 {
			t.Fatalf("Execute(%v) = %d: %s", args, code, readFile(t, stderr))
		}
		for _, line := range strings.Split(readFile(t, stdout), "\n") {
			if n := utf8.RuneCountInString(line); n > 80 {
				t.Errorf("sqd %v: line of %d columns: %q", args, n, line)
			}
		}
		for _, sub := range c.Commands() {
			walk(sub)
		}
	}
	walk(a.newRootCmd())
}

// The suggested command corrects the word the error is about, wherever else it stands.
func TestCorrect_TheWordMeant(t *testing.T) {
	for _, tt := range []struct{ line, command, wrong, right, flag, want string }{
		{"use claud", "use", "claud", "claude1", "", "use claude1"},
		{"use --agent=claude claude", "use", "claude", "claude1", "", "use --agent=claude claude1"},
		{"use --agent claude --continue claude", "use", "claude", "claude1", "", "use --agent claude --continue claude1"},
		{"use claud --agent claud", "use", "claud", "claude", "--agent", "use claud --agent claude"},
		{"use claud --agent=claud", "use", "claud", "claude", "--agent", "use claud --agent=claude"},
		{"use use", "use", "use", "used", "", "use used"},
		{"--color never use claud", "use", "claud", "claude1", "", "--color never use claude1"},
		{"workspace add ab --claude ab", "workspace add", "ab", "abc", "--claude", "workspace add ab --claude abc"},
		{"run claude --account claude -- claude", "run", "claude", "claude1", "--account", "run claude --account claude1 -- claude"},
		{"wokspace add wokspace", "", "wokspace", "workspace", "", "workspace add wokspace"},
		{"account remove a2 --yes=true -y", "account remove", "a2", "a1", "", "account remove a1"},
		{"account remove a2 --ye", "account remove", "--ye", "--yes", "", "account remove a2 --yes"},
		{"account add claude x --auth=api-ky", "account add", "api-ky", "api-key", "--auth", "account add claude x --auth=api-key"},
	} {
		a := &app{getenv: func(string) string { return "" }, args: strings.Fields(tt.line)}
		a.cmd, _, _ = a.newRootCmd().Find(strings.Fields(tt.command))
		e := msg.New("usage.invalid", map[string]string{"command": tt.command, "wrong": tt.wrong, "suggestion": tt.right, "wrong_flag": tt.flag})
		a.correct(e)
		if got := e.Args["fix"]; got != "sqd "+tt.want {
			t.Errorf("%s: %q, want %q", tt.line, got, "sqd "+tt.want)
		}
	}
}
