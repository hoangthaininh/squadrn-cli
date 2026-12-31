// Package msg holds every user-visible string: the error catalog keyed by public error
// codes and the ordinary messages, with their placeholders and plural forms.
package msg

import (
	"maps"
	"runtime"
	"strings"
)

// Error is a user-facing error identified by a stable code from the catalog.
type Error struct {
	Code string            // "<domain>.<reason>"
	Args map[string]string // values for the placeholders of the code's messages
	// Problems is the list a count in the message refers to, such as the rules a profile
	// breaks; printed before the error and kept in its JSON.
	Problems []Problem
}

// Problem is one item of an error's list: Path is where, such as a TOML key path, and may be
// empty; Message is a catalog sentence.
type Problem struct{ Path, Message string }

// New returns an error for code with the given placeholder values.
func New(code string, args map[string]string) *Error {
	return &Error{Code: code, Args: args}
}

// Error returns the first line of the message, without the "error:" prefix.
func (e *Error) Error() string {
	what, _, _ := Render(e)
	return what
}

// Known reports whether code is in the error catalog.
func Known(code string) bool {
	_, ok := codes[code]
	return ok
}

// ExitCode returns the exit code for code; an unknown code is a runtime error (1).
func ExitCode(code string) int {
	if c, ok := codes[code]; ok {
		return c.exit
	}
	return 1
}

// Render returns the three lines of an error: what happened, why, and what to run next.
// An unknown code renders as internal.unexpected, naming the code.
func Render(e *Error) (what, why, run string) {
	c, args := lookup(e)
	why = fill(c.why, args)
	if e.Code == "state.io_failed" && args["unchanged"] != "" {
		why = Text("io.nothing_changed", nil) // a dry run, or a failure before the first write
	}
	if e.Code == "usage.invalid" {
		// The reason depends on what was wrong: a suggestion, or a sentence from Text.
		switch {
		case args["suggestion"] != "":
			why = Text("usage.suggestion", map[string]string{"suggestion": args["suggestion"]})
		case args["why"] != "":
			why = args["why"]
		}
	}
	command, note := RunParts(e)
	return c.what.format(args), why, command + note
}

// opener is the command that shows a page in the browser, the {open} of the catalog. macOS has
// open; on Linux not every system does.
func opener() string {
	if runtime.GOOS == "darwin" {
		return "open"
	}
	return "xdg-open"
}

// RunParts splits the Run: entry of e into the command and the note. command is empty when
// no command fixes the problem; note is then the explanation to print instead. A usage error
// whose Args hold "fix" runs that command, such as the command line with a typo corrected,
// instead of the help.
func RunParts(e *Error) (command, note string) {
	c, args := lookup(e)
	if e.Code == "usage.invalid" && args["fix"] != "" {
		return Escape(args["fix"]), ""
	}
	return fill(c.run, args), fill(c.note, args)
}

func lookup(e *Error) (code, map[string]string) {
	if c, ok := codes[e.Code]; ok {
		if strings.HasPrefix(c.run, "{open} ") {
			args := map[string]string{"open": opener()}
			maps.Copy(args, e.Args)
			return c, args
		}
		return c, e.Args
	}
	return codes["internal.unexpected"], map[string]string{"summary": e.Code}
}
