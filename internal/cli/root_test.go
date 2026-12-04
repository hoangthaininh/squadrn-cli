package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
		{name: "unknown shorthand", args: []string{"-v"}, wantCode: exitUsage, wantStderr: "error: unknown flag -v\n"},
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

func TestExecute_RejectsCobraCompletionCommand(t *testing.T) {
	stdout, stderr := tempFile(t, "stdout"), tempFile(t, "stderr")

	code := Execute([]string{"completion", "fish"}, nil, stdout, stderr, noEnv)

	if code != exitUsage {
		t.Fatalf("Execute(completion) = %d, want %d: completion lands in a later milestone", code, exitUsage)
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
		"  squadrn stopped there and recorded any changes it had already made.\n" +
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
