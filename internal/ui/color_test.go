package ui

import (
	"os"
	"path/filepath"
	"testing"
)

// TestColorEnabled_DecisionOrder is the M1 acceptance table: the --color flag, then
// CLICOLOR_FORCE, then NO_COLOR, then TERM=dumb, then whether the stream is a terminal.
func TestColorEnabled_DecisionOrder(t *testing.T) {
	tests := []struct {
		name string
		tty  bool
		flag string
		env  map[string]string
		want bool
	}{
		{name: "1 flag always beats NO_COLOR and a pipe", flag: "always", env: map[string]string{"NO_COLOR": "1"}, want: true},
		{name: "1 flag never beats CLICOLOR_FORCE and a terminal", tty: true, flag: "never", env: map[string]string{"CLICOLOR_FORCE": "1"}, want: false},
		{name: "1 flag auto falls through", tty: true, flag: "auto", want: true},
		{name: "2 CLICOLOR_FORCE turns color on for a pipe", env: map[string]string{"CLICOLOR_FORCE": "1"}, want: true},
		{name: "2 CLICOLOR_FORCE beats NO_COLOR", env: map[string]string{"CLICOLOR_FORCE": "1", "NO_COLOR": "1"}, want: true},
		{name: "2 CLICOLOR_FORCE=0 is ignored", env: map[string]string{"CLICOLOR_FORCE": "0"}, want: false},
		{name: "3 NO_COLOR turns color off on a terminal", tty: true, env: map[string]string{"NO_COLOR": "1"}, want: false},
		{name: "3 empty NO_COLOR is ignored", tty: true, env: map[string]string{"NO_COLOR": ""}, want: true},
		{name: "3 NO_COLOR beats TERM", tty: true, env: map[string]string{"NO_COLOR": "1", "TERM": "xterm"}, want: false},
		{name: "4 TERM=dumb turns color off on a terminal", tty: true, env: map[string]string{"TERM": "dumb"}, want: false},
		{name: "4 CLICOLOR_FORCE beats TERM=dumb", tty: true, env: map[string]string{"TERM": "dumb", "CLICOLOR_FORCE": "1"}, want: true},
		{name: "5 a pipe or file has no color", want: false},
		{name: "5 a terminal has color", tty: true, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			getenv := func(k string) string { return tt.env[k] }
			if got := colorEnabled(tt.tty, tt.flag, getenv); got != tt.want {
				t.Fatalf("colorEnabled(tty=%v, %q, %v) = %v, want %v", tt.tty, tt.flag, tt.env, got, tt.want)
			}
		})
	}
}

func TestColorEnabled_RegularFileIsNotATerminal(t *testing.T) {
	f, err := os.Create(filepath.Join(t.TempDir(), "out"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	none := func(string) string { return "" }

	if ColorEnabled(f, "auto", none) {
		t.Fatal("a regular file got color")
	}
	if !ColorEnabled(f, "always", none) {
		t.Fatal("--color always was ignored")
	}
	if ColorEnabled(nil, "", none) {
		t.Fatal("a nil stream got color")
	}
}

func TestNew_DecidesColorPerStream(t *testing.T) {
	out, errOut := tempFile(t, "out"), tempFile(t, "err")
	isTerm := func(f *os.File) bool { return f == out }

	p := newPrinter(out, errOut, Options{}, isTerm)

	if !p.outColor || p.errColor {
		t.Fatalf("outColor=%v errColor=%v, want stdout colored and stderr plain", p.outColor, p.errColor)
	}
}
