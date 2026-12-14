package ui

import (
	"errors"
	"io"
	"strings"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

// ErrCancelled means the user pressed Ctrl+C while being asked; the command stops with exit
// code 130.
var ErrCancelled = errors.New("cancelled by the user")

// ErrDeclined means the user answered no, or closed the input, at a question; the command
// stops with exit code 1, as any command that did not do what it was asked.
var ErrDeclined = errors.New("declined by the user")

// Confirm asks a yes/no question on stderr. Enter takes safeDefault, shown in capitals.
// --yes answers yes without asking. In JSON or quiet mode (which hides the plan being
// confirmed), or without a terminal on stdin and stderr, it never asks and returns
// usage.confirmation_required.
func (p *Printer) Confirm(question string, safeDefault bool) (bool, error) {
	if p.opts.Yes {
		return true, nil
	}
	if err := p.canAsk(); err != nil {
		return false, err
	}
	choices := msg.Text("confirm.choices", nil)
	if safeDefault {
		choices = msg.Text("confirm.choices_yes", nil)
	}
	for {
		p.prompt(question + " " + paint(p.errColor, dim, choices))
		line, err := p.readLine()
		if err != nil {
			return false, err
		}
		switch strings.ToLower(strings.TrimSpace(line)) {
		case "":
			return safeDefault, nil
		case "y", "yes":
			return true, nil
		case "n", "no":
			return false, nil
		}
	}
}

// ConfirmTyped asks the user to type word exactly, such as an account name before deleting
// its directory; Enter or "y" is not enough. --yes answers it, so scripts stay possible.
func (p *Printer) ConfirmTyped(question, word string) (bool, error) {
	if p.opts.Yes {
		return true, nil
	}
	if err := p.canAsk(); err != nil {
		return false, err
	}
	p.prompt(question)
	line, err := p.readLine()
	if err != nil {
		return false, err
	}
	return strings.TrimRight(line, "\r\n") == word, nil
}

// Ask asks a question that takes a line of text and returns the answer without the line
// break or surrounding spaces; it needs a terminal like Confirm.
func (p *Printer) Ask(question string) (string, error) {
	if err := p.canAsk(); err != nil {
		return "", err
	}
	p.prompt(question)
	line, err := p.readLine()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(line), nil
}

// Interactive reports whether a question can be asked: a terminal, and neither --json nor
// --quiet.
func (p *Printer) Interactive() bool { return p.canAsk() == nil }

func (p *Printer) canAsk() error {
	var reason string
	switch {
	case p.opts.JSON:
		reason = msg.Text("confirm.json", nil)
	case p.opts.Quiet:
		reason = msg.Text("confirm.quiet", nil)
	case !p.interactive:
		reason = msg.Text("confirm.no_terminal", nil)
	default:
		return nil
	}
	retry := p.opts.Retry
	if retry == "" {
		retry = strings.TrimSpace(p.opts.Command + " --yes")
	}
	return msg.New("usage.confirmation_required", map[string]string{"command_line": retry, "reason": reason})
}

// Cancelled tells the user that a cancelled question left their files as they were.
func (p *Printer) Cancelled() {
	_ = p.write(p.err, msg.Text("cancelled", nil)+"\n")
}

func (p *Printer) prompt(text string) {
	_ = p.write(p.err, paint(p.errColor, p.brand, "?")+" "+text+" ")
}

// readLine reads one answer. Ctrl+C while waiting cancels: the signal is caught only for the
// duration of the question. The reading goroutine is left behind, as the command then exits.
func (p *Printer) readLine() (string, error) {
	sig, stop := p.interrupts()
	defer stop()
	type result struct {
		line string
		err  error
	}
	done := make(chan result, 1)
	go func() {
		line, err := p.in.ReadString('\n')
		done <- result{line, err}
	}()
	select {
	case r := <-done:
		if errors.Is(r.err, io.EOF) && r.line != "" {
			return r.line, nil
		}
		if r.err != nil {
			_ = p.write(p.err, "\n")
			if errors.Is(r.err, io.EOF) {
				return "", ErrDeclined
			}
			// A terminal that went away (EIO) is a system failure, not a bug in squadrn.
			return "", msg.IOError(msg.Text("io.read", nil), msg.Text("io.stdin", nil), r.err)
		}
		return r.line, nil
	case <-sig:
		_ = p.write(p.err, "\n")
		return "", ErrCancelled
	}
}
