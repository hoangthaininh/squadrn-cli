package ui

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

func stdinWith(t *testing.T, input string) *os.File {
	t.Helper()
	f := tempFile(t, "stdin")
	if _, err := f.WriteString(input); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestConfirm_Answers(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		safeDefault bool
		want        bool
		prompt      string
	}{
		{"enter takes the safe no", "\n", false, false, "? Apply these changes? [y/N] "},
		{"enter takes a yes default", "\n", true, true, "? Apply these changes? [Y/n] "},
		{"y", "y\n", false, true, ""},
		{"YES in capitals", "YES\n", false, true, ""},
		{"no", "no\n", true, false, ""},
		{"asks again after a bad answer", "maybe\ny\n", false, true, "? Apply these changes? [y/N] ? Apply these changes? [y/N] "},
		{"last line without newline", "y", false, true, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t, Options{Stdin: stdinWith(t, tt.input)}, true)

			got, err := h.p.Confirm("Apply these changes?", tt.safeDefault)

			if err != nil || got != tt.want {
				t.Fatalf("Confirm() = %v, %v, want %v", got, err, tt.want)
			}
			if tt.prompt != "" && h.stderr(t) != tt.prompt {
				t.Fatalf("prompt = %q, want %q", h.stderr(t), tt.prompt)
			}
			if h.stdout(t) != "" {
				t.Fatal("the prompt went to stdout")
			}
		})
	}
}

func TestConfirm_YesSkipsTheQuestion(t *testing.T) {
	h := newHarness(t, Options{Yes: true}, false)

	got, err := h.p.Confirm("Apply these changes?", false)

	if err != nil || !got || h.stderr(t) != "" {
		t.Fatalf("Confirm() = %v, %v; stderr %q", got, err, h.stderr(t))
	}
}

// Without a terminal the printer never asks: it fails with usage.confirmation_required (exit 2).
func TestConfirm_NoTerminalRequiresYes(t *testing.T) {
	for _, opts := range []Options{{Command: "sync"}, {Command: "sync", JSON: true}} {
		terminal := opts.JSON // JSON mode refuses even on a terminal
		h := newHarness(t, opts, terminal)

		_, err := h.p.Confirm("Apply these changes?", false)

		var me *msg.Error
		if !errors.As(err, &me) || me.Code != "usage.confirmation_required" || me.Args["command_line"] != "sync --yes" {
			t.Fatalf("Confirm() error = %v, want usage.confirmation_required for sync", err)
		}
		if msg.ExitCode(me.Code) != 2 {
			t.Fatalf("exit code = %d, want 2", msg.ExitCode(me.Code))
		}
		if h.stderr(t) != "" {
			t.Fatal("asked a question without a terminal")
		}
	}
}

// Closing the input (Ctrl+D) declines; only Ctrl+C cancels with 130.
func TestConfirm_EndOfInputDeclines(t *testing.T) {
	h := newHarness(t, Options{Stdin: stdinWith(t, "")}, true)

	if _, err := h.p.Confirm("Apply these changes?", false); !errors.Is(err, ErrDeclined) {
		t.Fatalf("Confirm() error = %v, want ErrDeclined", err)
	}
}

func TestConfirm_InterruptCancels(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close(); _ = w.Close() })
	h := newHarness(t, Options{Stdin: r}, true)
	sig := make(chan os.Signal, 1)
	sig <- os.Interrupt
	h.p.interrupts = func() (<-chan os.Signal, func()) { return sig, func() {} }

	_, err = h.p.Confirm("Apply these changes?", false)

	if !errors.Is(err, ErrCancelled) {
		t.Fatalf("Confirm() error = %v, want ErrCancelled", err)
	}
	if !strings.HasSuffix(h.stderr(t), "\n") {
		t.Fatal("the cursor was left on the prompt line")
	}
}

func TestConfirmTyped_RequiresTheExactWord(t *testing.T) {
	tests := []struct {
		input string
		want  bool
	}{
		{"acme-claude\n", true},
		{"y\n", false},
		{"\n", false},
		{"ACME-CLAUDE\n", false},
		{"acme-claude \n", false},
	}
	for _, tt := range tests {
		h := newHarness(t, Options{Stdin: stdinWith(t, tt.input)}, true)

		got, err := h.p.ConfirmTyped(`Type "acme-claude" to delete ~/x:`, "acme-claude")

		if err != nil || got != tt.want {
			t.Errorf("ConfirmTyped(%q) = %v, %v, want %v", tt.input, got, err, tt.want)
		}
		if h.stderr(t) != `? Type "acme-claude" to delete ~/x: ` {
			t.Errorf("prompt = %q", h.stderr(t))
		}
	}
}

func TestConfirmTyped_NoTerminalRequiresYes(t *testing.T) {
	h := newHarness(t, Options{Command: "account purge"}, false)

	_, err := h.p.ConfirmTyped("Type it:", "x")

	var me *msg.Error
	if !errors.As(err, &me) || me.Code != "usage.confirmation_required" {
		t.Fatalf("ConfirmTyped() error = %v", err)
	}
	yes := newHarness(t, Options{Yes: true}, false)
	if ok, err := yes.p.ConfirmTyped("Type it:", "x"); !ok || err != nil {
		t.Fatalf("ConfirmTyped with --yes = %v, %v", ok, err)
	}
}

func TestConfirm_NeedsStdinAndStderrTerminals(t *testing.T) {
	out, errOut := tempFile(t, "out"), tempFile(t, "err")
	in := stdinWith(t, "y\n")
	onlyStdout := func(f *os.File) bool { return f == out }

	p := newPrinter(out, errOut, Options{Stdin: in, Getenv: func(string) string { return "" }}, onlyStdout)
	_, err := p.Confirm("Apply?", false)

	var me *msg.Error
	if !errors.As(err, &me) || me.Code != "usage.confirmation_required" {
		t.Fatalf("Confirm() with only stdout on a terminal = %v, want usage.confirmation_required", err)
	}
}

// The error names why squadrn would not ask, so the user knows what to change.
func TestConfirm_RefusalNamesTheReason(t *testing.T) {
	tests := []struct {
		name     string
		opts     Options
		terminal bool
		want     string
	}{
		{"no terminal", Options{}, false, "confirmation needed but no terminal is attached"},
		{"json", Options{JSON: true}, true, "confirmation needed but --json never asks"},
		// Quiet hides the plan, so a yes would approve changes the user never saw.
		{"quiet at a terminal", Options{Quiet: true}, true, "confirmation needed but --quiet hides what would change"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.opts.Stdin = stdinWith(t, "y\n")
			tt.opts.Command = "sync"
			h := newHarness(t, tt.opts, tt.terminal)

			ok, err := h.p.Confirm("Apply these changes?", false)

			var e *msg.Error
			if ok || !errors.As(err, &e) || e.Code != "usage.confirmation_required" || e.Error() != tt.want {
				t.Fatalf("Confirm() = %v, %v, want refusal %q", ok, err, tt.want)
			}
			if _, _, run := msg.Render(e); run != "sqd sync --yes" {
				t.Fatalf("run = %q", run)
			}
			if _, err := h.p.ConfirmTyped("Type it:", "x"); !errors.As(err, &e) || e.Error() != tt.want {
				t.Fatalf("ConfirmTyped() error = %v", err)
			}
		})
	}
}

func TestConfirm_QuietWithYesProceeds(t *testing.T) {
	h := newHarness(t, Options{Quiet: true, Yes: true}, true)

	if ok, err := h.p.Confirm("Apply these changes?", false); !ok || err != nil {
		t.Fatalf("Confirm() = %v, %v", ok, err)
	}
}

func TestCancelled_GoesToStderr(t *testing.T) {
	h := newHarness(t, Options{}, false)

	h.p.Cancelled()

	if h.stderr(t) != "Cancelled; nothing was changed.\n" || h.stdout(t) != "" {
		t.Fatalf("stderr = %q, stdout = %q", h.stderr(t), h.stdout(t))
	}
}

// A read that fails for another reason than the end of input is a file system error, not a
// cancel, so the command does not exit 130 for a broken stdin.
func TestConfirm_ReadErrorIsIOFailed(t *testing.T) {
	dir, err := os.Open(t.TempDir()) // reading a directory fails with EISDIR
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = dir.Close() })
	h := newHarness(t, Options{Stdin: dir}, true)

	_, err = h.p.Confirm("Apply these changes?", false)

	var e *msg.Error
	if !errors.As(err, &e) || e.Code != "state.io_failed" || !strings.HasPrefix(e.Error(), "could not read standard input: ") {
		t.Fatalf("Confirm() error = %v, want state.io_failed on standard input", err)
	}
}
