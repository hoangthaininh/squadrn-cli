// Package ui renders output in squadrn's three modes: a terminal user, a pipe or file, and
// JSON for machines. Results go to stdout; prompts, warnings and errors go to stderr.
package ui

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"

	"golang.org/x/term"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

const maxWidth = 100

// Options configure a Printer.
type Options struct {
	Stdin   *os.File
	Color   string // auto (or empty), always or never
	JSON    bool
	Quiet   bool
	Verbose bool
	Yes     bool
	Command string // command path after "sqd", such as "account add"; for hints and JSON
	Home    string // paths under it are shown with ~
	Getenv  func(string) string
}

// Printer writes all user-facing output.
type Printer struct {
	out, err    *os.File
	in          *bufio.Reader
	opts        Options
	outColor    bool
	errColor    bool
	interactive bool // stdin and stderr are terminals, so a question can be asked and answered
	width       int  // wrap width for stderr
	interrupts  func() (<-chan os.Signal, func())
}

// New returns a Printer for the given streams.
func New(stdout, stderr *os.File, opts Options) *Printer {
	return newPrinter(stdout, stderr, opts, isTerminal)
}

func newPrinter(stdout, stderr *os.File, opts Options, isTerm func(*os.File) bool) *Printer {
	if opts.Getenv == nil {
		opts.Getenv = func(string) string { return "" }
	}
	p := &Printer{
		out:         stdout,
		err:         stderr,
		opts:        opts,
		outColor:    colorEnabled(isTerm(stdout), opts.Color, opts.Getenv),
		errColor:    colorEnabled(isTerm(stderr), opts.Color, opts.Getenv),
		interactive: opts.Stdin != nil && isTerm(opts.Stdin) && isTerm(stderr),
		width:       maxWidth,
		interrupts:  notifyInterrupt,
	}
	if opts.Stdin != nil {
		p.in = bufio.NewReader(opts.Stdin)
	}
	if isTerm(stderr) {
		if w, _, err := term.GetSize(fd(stderr)); err == nil && w > 0 && w < maxWidth {
			p.width = w
		}
	}
	return p
}

// Status prints one check result: a level label (ok, warn, fail, skip), an area and a message.
// Quiet mode keeps failures only; JSON mode prints nothing.
func (p *Printer) Status(level, area, message string) {
	if p.opts.JSON || (p.opts.Quiet && level != "fail") {
		return
	}
	label := fmt.Sprintf("%-5s", level)
	if s, ok := levelStyles[level]; ok {
		label = paint(p.outColor, s, label)
	}
	_, _ = fmt.Fprintf(p.out, "  %s %-7s %s\n", label, area, message)
}

var levelStyles = map[string]style{"ok": green, "warn": yellow, "fail": red, "skip": dim}

// Error prints err in three parts: what happened, why, and what to run next. An error that
// is not a *msg.Error is a bug and is shown as internal.unexpected. In JSON mode the error
// goes into the JSON envelope on stdout instead.
func (p *Printer) Error(err error) {
	e := asMsg(err)
	if p.opts.JSON {
		_ = p.JSON(p.opts.Command, nil, []*msg.Error{e})
		return
	}
	what, why, run := msg.Render(e)
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s\n", paint(p.errColor, red, msg.Text("error.label", nil)), what)
	for _, line := range wrap(why, p.width-2) {
		fmt.Fprintf(&b, "  %s\n", line)
	}
	if isExplanation(run) {
		for _, line := range wrap(run, p.width-2) {
			fmt.Fprintf(&b, "  %s\n", line)
		}
	} else {
		label, rest := split(msg.Text("hint.run", map[string]string{"command": cut}))
		fmt.Fprintf(&b, "  %s %s%s\n", paint(p.errColor, dim, label), paint(p.errColor, cyan, run), rest)
	}
	_, _ = p.err.WriteString(b.String())
}

func asMsg(err error) *msg.Error {
	var e *msg.Error
	if errors.As(err, &e) {
		return e
	}
	return msg.New("internal.unexpected", map[string]string{"summary": err.Error()})
}

// isExplanation tells a Run: entry that is a sentence from one that is a command.
func isExplanation(run string) bool {
	return run != "" && run[0] >= 'A' && run[0] <= 'Z'
}

// cut marks where a value goes in a labeled message, so the label can be styled on its own.
const cut = "\x00"

func split(s string) (label, rest string) {
	label, rest, _ = strings.Cut(s, cut)
	return strings.TrimSpace(label), rest
}

// wrap breaks s at spaces so no line exceeds width; a word longer than width stays whole.
func wrap(s string, width int) []string {
	var lines []string
	line := ""
	for _, word := range strings.Fields(s) {
		switch {
		case line == "":
			line = word
		case len(line)+1+len(word) <= width:
			line += " " + word
		default:
			lines = append(lines, line)
			line = word
		}
	}
	return append(lines, line)
}

func (p *Printer) display(path string) string {
	return xdg.Abbreviate(path, p.opts.Home)
}

func isTerminal(f *os.File) bool {
	return f != nil && term.IsTerminal(fd(f))
}

func fd(f *os.File) int {
	return int(f.Fd())
}

func notifyInterrupt() (<-chan os.Signal, func()) {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt)
	return ch, func() { signal.Stop(ch) }
}
