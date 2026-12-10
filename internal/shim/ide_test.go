package shim

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIsProgram(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "claude")
	plain := filepath.Join(dir, "notes.txt")
	for path, mode := range map[string]os.FileMode{exe: 0o755, plain: 0o644} {
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"), mode); err != nil { //nolint:gosec // a test program
			t.Fatal(err)
		}
	}
	tests := map[string]bool{
		exe:                          true,
		plain:                        false, // not executable
		dir:                          false, // a folder
		filepath.Join(dir, "gone"):   false,
		"claude":                     false, // relative: an argument, not the bundled binary
		"--output-format":            false,
		filepath.Join(".", "claude"): false,
	}
	for arg, want := range tests {
		if got := isProgram(arg); got != want {
			t.Errorf("isProgram(%q) = %v, want %v", arg, got, want)
		}
	}
}

// TestIDE_TakesTheBundledBinaryFromTheFirstArgument: the editor passes its own Claude Code
// first. Taken as the binary, the shim needs no claude on PATH and goes on to the depth
// check, which stops it here before any exec; any other first argument leaves the binary to
// PATH, where there is none.
func TestIDE_TakesTheBundledBinaryFromTheFirstArgument(t *testing.T) {
	bundled := filepath.Join(t.TempDir(), "claude")
	if err := os.WriteFile(bundled, []byte("#!/bin/sh\n"), 0o755); err != nil { //nolint:gosec // a test program
		t.Fatal(err)
	}
	notExecutable := filepath.Join(t.TempDir(), "claude")
	if err := os.WriteFile(notExecutable, []byte("#!/bin/sh\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PATH", "")
	t.Setenv("SQUADRN_DISABLE", "")
	t.Setenv("SQUADRN_SHIM_DEPTH", "3")

	tests := []struct {
		name   string
		args   []string
		code   int
		stderr string
	}{
		{"bundled binary", []string{bundled, "--output-format", "stream-json"}, 1, "called itself 4 times"},
		{"no binary", []string{"--version"}, 4, "claude is not installed"},
		{"not executable", []string{notExecutable, "--version"}, 4, "claude is not installed"},
		{"no arguments", nil, 4, "claude is not installed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, stderr := captureStderr(t, func() int { return IDE("dev", tt.args) })
			if code != tt.code || !strings.Contains(stderr, tt.stderr) {
				t.Fatalf("IDE(%q) = %d, stderr %q; want %d and %q", tt.args, code, stderr, tt.code, tt.stderr)
			}
		})
	}
}

// captureStderr runs f with os.Stderr going to a file and returns what f wrote there.
func captureStderr(t *testing.T, f func() int) (int, string) {
	t.Helper()
	file, err := os.CreateTemp(t.TempDir(), "stderr")
	if err != nil {
		t.Fatal(err)
	}
	saved := os.Stderr
	os.Stderr = file
	code := f()
	os.Stderr = saved
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(file.Name())
	if err != nil {
		t.Fatal(err)
	}
	return code, string(b)
}
