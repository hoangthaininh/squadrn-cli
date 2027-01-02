package shim

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The script survives any path, hands over every argument as it is, and never runs what a path holds.
func TestScript_OddPaths(t *testing.T) {
	dir := filepath.Join(t.TempDir(), `O'Neil "my" $(touch pwned) apps`)
	shims := filepath.Join(dir, "shims")
	if err := os.MkdirAll(shims, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	binary, claude := filepath.Join(dir, "squadrn"), filepath.Join(shims, "claude")
	write := func(path string, data []byte) {
		t.Helper()
		if err := os.WriteFile(path, data, 0o700); err != nil { //nolint:gosec // a test script that must run
			t.Fatal(err)
		}
	}
	write(binary, []byte("#!/bin/sh\nfor a; do printf '[%s]' \"$a\"; done\nexit 7\n"))
	write(claude, Script("claude", binary, shims, "/home/none"))
	run := func() (string, string, int) {
		var out, errOut strings.Builder
		cmd := exec.Command(claude, "-p", "a  b", "$HOME", "", "x\ny")
		cmd.Stdout, cmd.Stderr = &out, &errOut
		_ = cmd.Run()
		return out.String(), errOut.String(), cmd.ProcessState.ExitCode()
	}
	if out, errOut, code := run(); out != "[internal][shim][claude][-p][a  b][$HOME][][x\ny]" || errOut != "" || code != 7 {
		t.Errorf("out %q, stderr %q, exit %d", out, errOut, code)
	}
	if err := os.Remove(binary); err != nil {
		t.Fatal(err)
	}
	out, errOut, code := run()
	if out != "" || code != 127 || !strings.Contains(errOut, "error: squadrn is gone from "+binary+", so claude did not start\n") || strings.Count(errOut, "\n") != 3 {
		t.Errorf("gone: out %q, stderr %q, exit %d", out, errOut, code)
	}
	if _, err := os.Stat("pwned"); err == nil {
		t.Error("a path was run as a command")
	}
}

func TestCalled(t *testing.T) {
	if agent, rest, ok := Called([]string{"internal", "shim", "codex", "-x"}); !ok || agent != "codex" || len(rest) != 1 || rest[0] != "-x" {
		t.Errorf("%q %q %v", agent, rest, ok)
	}
	for _, args := range [][]string{nil, {"internal", "shim"}, {"internal", "hook", "x"}, {"sync", "shim", "claude"}} {
		if _, _, ok := Called(args); ok {
			t.Errorf("%q runs the shim", args)
		}
	}
}
