// Package msg holds every user-visible string: the error catalog keyed by public error
// codes and the ordinary messages, with their placeholders and plural forms.
package msg

// Error is a user-facing error identified by a stable code from the catalog.
type Error struct {
	Code string            // "<domain>.<reason>"
	Args map[string]string // values for the placeholders of the code's messages
}

// New returns an error for code with the given placeholder values.
func New(code string, args map[string]string) *Error {
	return &Error{Code: code, Args: args}
}

// Error returns the first line of the message, without the "error:" prefix.
func (e *Error) Error() string {
	what, _, _ := Render(e)
	return what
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
	c, ok := codes[e.Code]
	args := e.Args
	if !ok {
		c = codes["internal.unexpected"]
		args = map[string]string{"summary": e.Code}
	}
	why = fill(c.why, args)
	if e.Code == "usage.invalid" && args["suggestion"] != "" {
		why = Text("usage.suggestion", map[string]string{"suggestion": args["suggestion"]})
	}
	return c.what.format(args), why, fill(c.run, args)
}
