package ui

import (
	"encoding/json"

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

type jsonError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Hint    string `json:"hint"`
}

// JSON writes the one JSON object of machine mode: the stable envelope with data and errors.
// errors is always an array; data is null when the command has none.
func (p *Printer) JSON(command string, data any, errs []*msg.Error) error {
	env := envelope{Schema: jsonSchema, Command: command, OK: len(errs) == 0, Data: data, Errors: []jsonError{}}
	for _, e := range errs {
		what, _, run := msg.Render(e)
		env.Errors = append(env.Errors, jsonError{Code: e.Code, Message: what, Hint: run})
	}
	enc := json.NewEncoder(p.out)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(env)
}
