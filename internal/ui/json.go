package ui

import (
	"encoding/json"
	"strings"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

const jsonSchema = 1

type envelope struct {
	Schema  int         `json:"schema_version"`
	Command string      `json:"command"`
	OK      bool        `json:"ok"`
	Data    any         `json:"data"`
	Errors  []jsonError `json:"errors"`
}

// jsonError is one error of the envelope. Hint is only a command a script may run, empty
// when no command fixes the problem; Note is the prose that goes with it or replaces it.
type jsonError struct {
	Code     string        `json:"code"`
	Message  string        `json:"message"`
	Hint     string        `json:"hint"`
	Note     string        `json:"note"`
	Problems []jsonProblem `json:"problems,omitempty"`
}

// jsonProblem is one problem an error counts, such as a rule the profile breaks; path is
// empty when the problem has no place.
type jsonProblem struct {
	Path    string `json:"path"`
	Message string `json:"message"`
}

// JSON writes the one JSON object of machine mode: the stable envelope with data and errors.
// errors is always an array; data is null when the command has none. A code missing from
// the catalog is reported as internal.unexpected, as its message already is.
func (p *Printer) JSON(command string, data any, errs []*msg.Error) error {
	env := envelope{Schema: jsonSchema, Command: command, OK: len(errs) == 0, Data: data, Errors: []jsonError{}}
	for _, e := range errs {
		what, _, _ := msg.Render(e)
		command, note := msg.RunParts(e)
		code := e.Code
		if !msg.Known(code) {
			code = "internal.unexpected"
		}
		je := jsonError{Code: code, Message: what, Hint: command, Note: note}
		for _, pr := range e.Problems {
			je.Problems = append(je.Problems, jsonProblem{Path: pr.Path, Message: pr.Message})
		}
		env.Errors = append(env.Errors, je)
	}
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(env); err != nil {
		return err // data that cannot be encoded: a bug in the command
	}
	return p.write(p.out, b.String())
}
