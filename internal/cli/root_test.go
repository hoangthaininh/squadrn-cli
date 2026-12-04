package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExecute_ExitCodes(t *testing.T) {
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
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, stderr := tempFile(t, "stdout"), tempFile(t, "stderr")

			code := Execute(tt.args, stdout, stderr)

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

func TestExecute_NoDefaultCompletionCommand(t *testing.T) {
	stdout, stderr := tempFile(t, "stdout"), tempFile(t, "stderr")

	code := Execute([]string{"completion", "fish"}, stdout, stderr)

	if code != exitUsage {
		t.Fatalf("Execute(completion) = %d, want %d: completion lands in a later milestone", code, exitUsage)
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
