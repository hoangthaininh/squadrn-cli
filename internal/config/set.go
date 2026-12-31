package config

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
)

// Key is one top-level string key of config.toml that Set writes.
type Key struct{ Name, Value string }

// Set writes top-level string keys into config.toml and keeps every other byte: a key the
// file already has is replaced on its own line; a new one goes before the first table, as
// TOML wants. The user edits this file too, so it is never written from a Config.
func Set(path string, keys ...Key) error {
	data, err := os.ReadFile(path) //nolint:gosec // the config path is the user's own configuration
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return msg.IOError(msg.Text("io.read", nil), path, err)
	}
	for _, k := range keys {
		data = setKey(data, k)
	}
	return state.WriteAtomic(path, data, 0o600)
}

var tableHeader = regexp.MustCompile(`(?m)^[ \t]*\[`)

func setKey(data []byte, k Key) []byte {
	line := []byte(k.Name + " = " + tomlString(k.Value))
	top := data
	if loc := tableHeader.FindIndex(data); loc != nil {
		top = data[:loc[0]]
	}
	existing := regexp.MustCompile(`(?m)^[ \t]*` + regexp.QuoteMeta(k.Name) + `[ \t]*=.*$`)
	if loc := existing.FindIndex(top); loc != nil {
		return slices.Concat(data[:loc[0]], line, data[loc[1]:])
	}
	at := len(top)
	insert := slices.Concat(line, []byte{'\n'})
	if at > 0 && data[at-1] != '\n' {
		insert = append([]byte{'\n'}, insert...)
	}
	if at < len(data) {
		insert = append(insert, '\n')
	}
	return slices.Concat(data[:at], insert, data[at:])
}

var (
	adoptHeader = regexp.MustCompile(`(?m)^[ \t]*\[[ \t]*adopt[ \t]*\][ \t]*(#.*)?$\n?`)
	adoptClaude = regexp.MustCompile(`(?m)^[ \t]*claude[ \t]*=.*$\n?`)
)

// SetAdoptClaude writes claude = "<name>" under [adopt] in config.toml, or with an empty name
// takes it out, with the table when nothing else is in it; every other byte stays. A file that
// would not say so afterwards, as one with the key in another TOML form, is left as it is.
func SetAdoptClaude(path, home, name string) error {
	data, err := os.ReadFile(path) //nolint:gosec // the config path is the user's own configuration
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return msg.IOError(msg.Text("io.read", nil), path, err)
	}
	out := setAdoptClaude(data, name)
	c, err := parse(out, path, home)
	if err != nil {
		return err
	}
	if c.AdoptClaude != name {
		return invalid(path, "adopt.claude "+msg.Text("config.problem.by_hand", nil))
	}
	return state.WriteAtomic(path, out, 0o600)
}

func setAdoptClaude(data []byte, name string) []byte {
	line := []byte("claude = " + tomlString(name) + "\n")
	header := adoptHeader.FindIndex(data)
	if header == nil {
		if name == "" {
			return data
		}
		if len(data) > 0 {
			data = append(bytes.TrimRight(slices.Clone(data), "\n"), "\n\n"...)
		}
		return slices.Concat(data, []byte("[adopt]\n"), line)
	}
	end := len(data)
	if next := tableHeader.FindIndex(data[header[1]:]); next != nil {
		end = header[1] + next[0]
	}
	before, body, after := data[:header[1]], data[header[1]:end], data[end:]
	if loc := adoptClaude.FindIndex(body); loc != nil {
		body = slices.Concat(body[:loc[0]], body[loc[1]:])
	}
	switch {
	case name != "":
		if !bytes.HasSuffix(before, []byte{'\n'}) {
			line = slices.Concat([]byte{'\n'}, line)
		}
		return slices.Concat(before, line, body, after)
	case len(bytes.TrimSpace(body)) > 0:
		return slices.Concat(before, body, after)
	}
	before = bytes.TrimRight(data[:header[0]], "\n")
	if len(before) > 0 {
		before = append(slices.Clone(before), '\n')
		if len(after) > 0 {
			before = append(before, '\n')
		}
	}
	return slices.Concat(before, after)
}

// tomlString writes s as a TOML basic string. strconv.Quote is not one: TOML has no \x or
// \a escape. Control characters use TOML's own escapes or \uXXXX, every other character is
// written as it is, and a byte that is not UTF-8, which TOML cannot hold, becomes U+FFFD.
func tomlString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\b':
			b.WriteString(`\b`)
		case '\t':
			b.WriteString(`\t`)
		case '\n':
			b.WriteString(`\n`)
		case '\f':
			b.WriteString(`\f`)
		case '\r':
			b.WriteString(`\r`)
		default:
			if r < 0x20 || r == 0x7f {
				b.WriteString(`\u00`)
				b.WriteString(strconv.FormatInt(int64(r)>>4, 16))
				b.WriteString(strconv.FormatInt(int64(r)&0xf, 16))
				continue
			}
			b.WriteRune(r) // utf8.RuneError for a byte that is not UTF-8
		}
	}
	b.WriteByte('"')
	return b.String()
}
