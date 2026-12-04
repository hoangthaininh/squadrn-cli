package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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
		{name: "unknown flag", args: []string{"--nope"}, wantCode: exitUsage, wantStderr: "unknown flag: --nope"},
		{name: "version rejects arguments", args: []string{"version", "extra"}, wantCode: exitUsage, wantStderr: "unknown command"},
		{name: "unknown flag on a subcommand", args: []string{"version", "--nope"}, wantCode: exitUsage, wantStderr: "unknown flag: --nope"},
		{name: "help for a command", args: []string{"help", "version"}, wantCode: 0, wantStdout: "sqd version [flags]"},
		{name: "unknown help topic", args: []string{"help", "vrsion"}, wantCode: exitUsage, wantStderr: `unknown command "vrsion"`},
		{name: "unknown help topic suggests", args: []string{"help", "vrsion"}, wantCode: exitUsage, wantStderr: `Did you mean "version"?`},
		{name: "unknown help subtopic", args: []string{"help", "version", "extra"}, wantCode: exitUsage, wantStderr: `unknown command "extra"`},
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
	if errOut := readFile(t, stderr); !strings.HasPrefix(errOut, "error: ") {
		t.Fatalf("stderr = %q, want an error line", errOut)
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
