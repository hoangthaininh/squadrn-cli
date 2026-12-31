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
	"sync"
	"unicode/utf8"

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
	Yes     bool
	Command string // command path after "sqd", such as "account add"; for hints and JSON
	// Retry is the command line after "sqd" that answers yes, shell-quoted: the arguments
	// as typed plus --yes, for the Run: line of usage.confirmation_required.
	Retry  string
	Home   string // paths under it are shown with ~
	Getenv func(string) string
	// IsTerminal reports whether a stream is a terminal; nil is the real check. Tests set it
	// to drive the questions of a guided command.
	IsTerminal func(*os.File) bool
}

// Printer writes all user-facing output. Its methods may be called from several goroutines,
// such as checks running in parallel: each line is written whole, under one lock.
type Printer struct {
	out, err    *os.File
	in          *bufio.Reader
	opts        Options
	outColor    bool
	errColor    bool
	errTerm     bool // stderr is a terminal, so a progress line can be drawn and erased
	interactive bool // stdin and stderr are terminals, so a question can be asked and answered
	width       int  // wrap width for stderr
	outWidth    int  // wrap width for stdout; 0 when it is not a terminal, which keeps lines whole
	areaWidth   int  // the area column of Status lines; AlignAreas sets it
	brand       style
	interrupts  func() (<-chan os.Signal, func())

	mu       sync.Mutex
	progress string // the progress line on stderr, redrawn after other output
	failed   error  // the first failed write, as state.io_failed
}

// New returns a Printer for the given streams.
func New(stdout, stderr *os.File, opts Options) *Printer {
	if opts.IsTerminal != nil {
		return newPrinter(stdout, stderr, opts, opts.IsTerminal)
	}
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
		errTerm:     isTerm(stderr),
		interactive: opts.Stdin != nil && isTerm(opts.Stdin) && isTerm(stderr),
		width:       maxWidth,
		outWidth:    maxWidth,
		areaWidth:   defaultAreaWidth,
		brand:       brandStyle(opts.Getenv),
		interrupts:  notifyInterrupt,
	}
	if opts.Stdin != nil {
		p.in = bufio.NewReader(opts.Stdin)
	}
	p.width = termWidth(stderr, isTerm)
	if isTerm(stdout) {
		p.outWidth = termWidth(stdout, isTerm)
	} else {
		p.outWidth = 0 // a pipe or a file: one result per line, for grep and logs
	}
	return p
}

// termWidth is the wrap width for f: its terminal's width, at most maxWidth, or maxWidth when
// f is not a terminal.
func termWidth(f *os.File, isTerm func(*os.File) bool) int {
	if isTerm(f) {
		if w, _, err := term.GetSize(fd(f)); err == nil && w > 0 && w < maxWidth {
			return w
		}
	}
	return maxWidth
}

// minNoteWidth is the narrowest column a Fix note wraps in beside its code; narrower, the
// note goes under the code.
const minNoteWidth = 40

// defaultAreaWidth is the area column of Status lines before AlignAreas sets it.
const defaultAreaWidth = 7

// AlignAreas sizes the area column of Status lines to the longest of areas, so a long area
// such as "completion" does not push its message out of line.
func (p *Printer) AlignAreas(areas []string) {
	w := 0
	for _, a := range areas {
		w = max(w, utf8.RuneCountInString(msg.Escape(a)))
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.areaWidth = max(w, 1)
}

// statusIndent is the width of a Status line before its message: two spaces, the level in
// five columns, a space, the area column, a space.
func (p *Printer) statusIndent() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return 2 + 5 + 1 + p.areaWidth + 1
}

// hanging wraps text to the stdout width after a first line that starts at column indent,
// the lines after it indented to the same column. Without a terminal it stays one line.
func (p *Printer) hanging(indent int, text string) string {
	if p.outWidth == 0 {
		return text
	}
	return strings.Join(wrap(text, max(p.outWidth-indent, 20)), "\n"+strings.Repeat(" ", indent))
}

// Heading prints the title of a group of lines, such as "workspace acme", bold on stdout.
// Quiet and JSON modes print nothing.
func (p *Printer) Heading(text string) {
	if p.opts.JSON || p.opts.Quiet {
		return
	}
	_ = p.write(p.out, paint(p.outColor, bold, msg.Escape(text))+"\n")
}

// Status prints one check result: a level label (ok, info, warn, fail), an area and a message.
// Quiet mode keeps failures only; JSON mode prints nothing.
func (p *Printer) Status(level, area, message string) {
	if p.opts.JSON || (p.opts.Quiet && level != "fail") {
		return
	}
	label := fmt.Sprintf("%-5s", level)
	if s, ok := levelStyles[level]; ok {
		label = paint(p.outColor, s, label)
	}
	indent := p.statusIndent()
	_ = p.write(p.out, fmt.Sprintf("  %s %-*s %s\n", label, indent-9, msg.Escape(area), p.hanging(indent, msg.Escape(message))))
}

// levelStyles color the level labels; info is blue so it never reads as the brand color.
var levelStyles = map[string]style{"ok": green, "info": blue, "warn": yellow, "fail": red}

// Error prints err in three parts: what happened, why, and what to run next, after the
// problems the error counts, one "  <path>: <message>" line each. An error that is not a
// *msg.Error is a bug and is shown as internal.unexpected. In JSON mode the error, problems
// included, goes into the JSON envelope on stdout instead.
func (p *Printer) Error(err error) {
	e := asMsg(err)
	if p.opts.JSON {
		_ = p.JSON(p.opts.Command, nil, []*msg.Error{e})
		return
	}
	var b strings.Builder
	for _, pr := range e.Problems {
		b.WriteString("  " + msg.Escape(ProblemLine(pr)) + "\n")
	}
	_ = p.write(p.err, b.String()+p.threeParts(paint(p.errColor, red, msg.Text("error.label", nil)), e))
}

// ProblemLine is one problem of a list as text: "<path>: <message>", or the message alone.
func ProblemLine(pr msg.Problem) string {
	if pr.Path == "" {
		return pr.Message
	}
	return pr.Path + ": " + pr.Message
}

// Warn prints a problem that does not stop the command, in the three parts of an error under
// the warning label, on stderr. Quiet and JSON modes print no warnings.
func (p *Printer) Warn(e *msg.Error) {
	if p.opts.JSON || p.opts.Quiet {
		return
	}
	_ = p.write(p.err, p.threeParts(paint(p.errColor, yellow, msg.Text("warning.label", nil)), e))
}

// WarnLine prints a one-line warning under the warning label on stderr, for a problem that
// needs no reason or command, such as a file sync leaves to the user. Quiet and JSON modes
// print nothing.
func (p *Printer) WarnLine(text string) {
	if p.opts.JSON || p.opts.Quiet {
		return
	}
	_ = p.write(p.err, paint(p.errColor, yellow, msg.Text("warning.label", nil))+" "+msg.Escape(text)+"\n")
}

// Notice prints one line of text on stderr, where it stays out of what the command prints. Quiet
// and JSON modes print nothing.
func (p *Printer) Notice(text string) {
	if p.opts.JSON || p.opts.Quiet {
		return
	}
	_ = p.write(p.err, msg.Escape(text)+"\n")
}

// threeParts renders e after label: what happened, why, and the command to run or the note
// that replaces it, wrapped to the terminal.
func (p *Printer) threeParts(label string, e *msg.Error) string {
	what, why, _ := msg.Render(e)
	command, note := msg.RunParts(e)
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s\n", label, what)
	for _, line := range wrap(why, p.width-2) {
		fmt.Fprintf(&b, "  %s\n", line)
	}
	if command == "" {
		for _, line := range wrap(note, p.width-2) {
			fmt.Fprintf(&b, "  %s\n", line)
		}
	} else {
		fmt.Fprintf(&b, "  %s%s\n", p.hint(p.errColor, false, command), note)
	}
	return b.String()
}

// hint renders "Run: <command>", or "Next: <command>" when next is true. Only the command is
// colored, so what looks runnable can be copied and run.
func (p *Printer) hint(color, next bool, command string) string {
	label := msg.Text("hint.run", nil)
	if next {
		label = msg.Text("hint.next", nil)
	}
	return paint(color, dim, label) + " " + paint(color, p.brand, command)
}

// Next ends a successful result with the command to run next, on stdout. Quiet and JSON modes
// print nothing.
func (p *Printer) Next(command string) {
	if p.opts.JSON || p.opts.Quiet {
		return
	}
	_ = p.write(p.out, p.hint(p.outColor, true, msg.Escape(command))+"\n")
}

// NextSteps ends a successful result with the commands to run next, on stdout: one as a
// "Next: <command>" line, several as a numbered "Next steps:" list. Quiet and JSON modes print
// nothing.
func (p *Printer) NextSteps(commands []string) {
	if p.opts.JSON || p.opts.Quiet || len(commands) == 0 {
		return
	}
	if len(commands) == 1 {
		p.Next(commands[0])
		return
	}
	var b strings.Builder
	b.WriteString(paint(p.outColor, dim, msg.Text("hint.next_steps", nil)) + "\n")
	for i, c := range commands {
		fmt.Fprintf(&b, "  %d. %s\n", i+1, paint(p.outColor, p.brand, msg.Escape(c)))
	}
	_ = p.write(p.out, b.String())
}

// Fix prints, under the Status line of a check at level, the code of e and what to do: "Run:
// <command>", or the note when no command fixes it. It is indented to the message of the
// Status line and follows its rules: quiet mode keeps failures only, JSON mode prints nothing.
func (p *Printer) Fix(level string, e *msg.Error) {
	if p.opts.JSON || (p.opts.Quiet && level != "fail") {
		return
	}
	command, note := msg.RunParts(e)
	indent := p.statusIndent()
	code := msg.Escape(e.Code)
	// A command stays on one line, to be copied whole; a note wraps under itself, or under
	// the code when the code leaves it too little room.
	line := strings.Repeat(" ", indent) + paint(p.outColor, dim, code)
	switch at := indent + utf8.RuneCountInString(code) + 2; {
	case command != "":
		line += "  " + p.hint(p.outColor, false, msg.Escape(command))
	case p.outWidth == 0 || p.outWidth-at >= minNoteWidth:
		line += "  " + p.hanging(at, msg.Escape(note))
	default:
		line += "\n" + strings.Repeat(" ", indent+2) + p.hanging(indent+2, msg.Escape(note))
	}
	_ = p.write(p.out, line+"\n")
}

// Run ends a check that found problems with what to do about e, on stdout: "Run: <command>"
// and its note, or the note alone when no command fixes it. Quiet and JSON modes print
// nothing.
func (p *Printer) Run(e *msg.Error) {
	if p.opts.JSON || p.opts.Quiet {
		return
	}
	command, note := msg.RunParts(e)
	if command == "" {
		_ = p.write(p.out, msg.Escape(note)+"\n")
		return
	}
	_ = p.write(p.out, p.hint(p.outColor, false, msg.Escape(command))+msg.Escape(note)+"\n")
}

// Line prints a summary line on stdout, such as the count at the end of a check. Quiet and
// JSON modes print nothing.
func (p *Printer) Line(text string) {
	if p.opts.JSON || p.opts.Quiet {
		return
	}
	_ = p.write(p.out, msg.Escape(text)+"\n")
}

// Table prints rows under a header on stdout, columns aligned two spaces apart and the last
// one not padded. Cells are escaped; pass paths through Path first. JSON mode prints nothing.
func (p *Printer) Table(header []string, rows [][]string) {
	if p.opts.JSON {
		return
	}
	all := append([][]string{header}, rows...)
	widths := make([]int, len(header))
	for _, row := range all {
		for i, cell := range row {
			if i < len(widths) {
				widths[i] = max(widths[i], utf8.RuneCountInString(msg.Escape(cell)))
			}
		}
	}
	var b strings.Builder
	for _, row := range all {
		for i, cell := range row {
			if i >= len(widths) {
				break
			}
			cell = msg.Escape(cell)
			if i == len(widths)-1 || i == len(row)-1 {
				b.WriteString(cell)
				break
			}
			b.WriteString(cell + strings.Repeat(" ", widths[i]-utf8.RuneCountInString(cell)+2))
		}
		b.WriteString("\n")
	}
	_ = p.write(p.out, b.String())
}

// Help writes the text of a --help to stdout as it is, in every mode: the text comes from
// the catalog and the command tree, never from the user.
func (p *Printer) Help(text string) {
	_ = p.write(p.out, text)
}

// Brand paints the product name in the brand color when stdout has color.
func (p *Printer) Brand(name string) string {
	return paint(p.outColor, p.brand, name)
}

// Alert paints text yellow for a line another program shows in its own terminal, such as
// Claude Code's status line: stdout is a pipe there, so color follows --color,
// CLICOLOR_FORCE, NO_COLOR and TERM=dumb as it would for a terminal.
func (p *Printer) Alert(text string) string {
	return paint(colorEnabled(true, p.opts.Color, p.opts.Getenv), yellow, text)
}

// Path shows path the way output does, with ~ for the home directory; it does not escape.
func (p *Printer) Path(path string) string {
	return xdg.Abbreviate(path, p.opts.Home)
}

// Progress shows text as the progress line on stderr while work runs, and returns the
// function that erases it. The line is drawn only for a terminal user: never on a pipe, in
// quiet or JSON mode. Other output erases it first and draws it again after.
func (p *Printer) Progress(text string) (done func()) {
	if !p.errTerm || p.opts.JSON || p.opts.Quiet {
		return func() {}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.clearProgress()
	p.progress = truncate(msg.Escape(text), p.width-1)
	p.drawProgress()
	return func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		p.clearProgress()
		p.progress = ""
	}
}

// Err returns the first write that failed, as state.io_failed, so a command whose output was
// lost (a full disk, a closed terminal) does not exit 0. A closed pipe on stdout or stderr
// ends the process with SIGPIPE before any error is returned, as for other Unix tools.
func (p *Printer) Err() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.failed
}

// write writes s to f whole, under the lock, erasing the progress line first and drawing it
// again after. It returns the error of this write and keeps the first one for Err.
func (p *Printer) write(f *os.File, s string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.clearProgress()
	_, err := f.WriteString(s)
	p.drawProgress()
	if err == nil {
		return nil
	}
	stream := msg.Text("io.stdout", nil)
	if f == p.err {
		stream = msg.Text("io.stderr", nil)
	}
	err = msg.IOError(msg.Text("io.write", nil), stream, err)
	if p.failed == nil {
		p.failed = err
	}
	return err
}

// eraseLine moves to the start of the line and clears it (ANSI CR and EL).
const eraseLine = "\r\x1b[K"

func (p *Printer) clearProgress() {
	if p.progress != "" {
		_, _ = p.err.WriteString(eraseLine)
	}
}

func (p *Printer) drawProgress() {
	if p.progress != "" {
		_, _ = p.err.WriteString(p.progress)
	}
}

// truncate shortens s to width runes, so the progress line never wraps and can be erased.
func truncate(s string, width int) string {
	if width < 1 || utf8.RuneCountInString(s) <= width {
		return s
	}
	return string([]rune(s)[:width])
}

func asMsg(err error) *msg.Error {
	var e *msg.Error
	if errors.As(err, &e) {
		return e
	}
	return msg.New("internal.unexpected", map[string]string{"summary": err.Error()})
}

// wrap breaks s at spaces so no line exceeds width, counted in runes; a word longer than
// width stays whole.
func wrap(s string, width int) []string {
	var lines []string
	line := ""
	for _, word := range strings.Fields(s) {
		switch {
		case line == "":
			line = word
		case utf8.RuneCountInString(line)+1+utf8.RuneCountInString(word) <= width:
			line += " " + word
		default:
			lines = append(lines, line)
			line = word
		}
	}
	return append(lines, line)
}

func (p *Printer) display(path string) string {
	return msg.Escape(xdg.Abbreviate(path, p.opts.Home))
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
