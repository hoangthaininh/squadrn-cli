package profile

import (
	"bytes"
	"errors"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2/unstable"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

// Key is a string key of a table and its new value; an empty value takes the key out.
type Key struct{ Name, Value string }

// PlanAccountKeys works out the profile at path with keys of [account.<name>] set or taken
// out, and keeps everything else as it is, comments included. Like PlanRemoval it compares the
// result with expect, the same change to the profile as read: a form this code does not know,
// such as an inline table, is profile.not_editable and never damaged.
func PlanAccountKeys(path, name string, keys []Key, expect func(*Profile), getenv func(string) string) (Removal, error) {
	table := []string{"account", name}
	r, err := planChange(path, func(data []byte) []byte { return withKeys(data, table, keys) }, expect, getenv)
	if errors.Is(err, errOtherResult) {
		return Removal{}, msg.New("profile.not_editable", map[string]string{"table": strings.Join(table, "."), "path": path})
	}
	return r, err
}

// keySpan is one key of a table: the bytes of its value, and the line it stands on.
type keySpan struct{ line, start, end int }

// withKeys is data with keys set in table. A key that is there keeps its place, its spaces and
// the comment after it; a new one goes under the last key, its "=" below the one above.
func withKeys(data []byte, table []string, keys []Key) []byte {
	for _, k := range keys {
		spans, last := tableKeys(data, table)
		if last < 0 {
			return data // no such table, or one without keys: the caller sees no change
		}
		at, ok := spans[k.Name]
		lineEnd := func(from int) int {
			if n := bytes.IndexByte(data[from:], '\n'); n >= 0 {
				return from + n + 1
			}
			return len(data)
		}
		switch {
		case ok && k.Value == "":
			data = slices.Concat(data[:at.line], data[lineEnd(at.end):])
		case ok:
			data = slices.Concat(data[:at.start], []byte(quoted(k.Value)), data[at.end:])
		case k.Value != "":
			end := lineEnd(last)
			newline := "\n"
			if bytes.Contains(data, []byte("\r\n")) {
				newline = "\r\n"
			}
			line := newKeyLine(data, last, k)
			if end == len(data) && !bytes.HasSuffix(data, []byte("\n")) {
				line = newline + line
			} else {
				line += newline
			}
			data = slices.Concat(data[:end], []byte(line), data[end:])
		}
	}
	return data
}

// newKeyLine is k as a line, without its ending, that lines up with the one offset at stands on.
func newKeyLine(data []byte, at int, k Key) string {
	above := string(data[bytes.LastIndexByte(data[:at], '\n')+1 : at])
	indent := above[:len(above)-len(strings.TrimLeft(above, " \t"))]
	width := strings.IndexByte(above, '=') - len(indent) - 1 // the name and its padding
	name := k.Name
	if pad := width - len(name); pad > 0 {
		name += strings.Repeat(" ", pad)
	}
	return indent + name + " = " + quoted(k.Value)
}

// tableKeys finds the keys written under the header of table, and the end of the last value,
// or -1. The document already parsed, so the parser cannot fail here.
func tableKeys(data []byte, table []string) (map[string]keySpan, int) {
	spans, last := map[string]keySpan{}, -1
	var p unstable.Parser
	p.Reset(data)
	var here []string
	for p.NextExpression() {
		e := p.Expression()
		var path []string
		first := -1
		for it := e.Key(); it.Next(); {
			if first < 0 {
				first = int(it.Node().Raw.Offset)
			}
			path = append(path, string(it.Node().Data))
		}
		if e.Kind != unstable.KeyValue {
			here = path
			continue
		}
		if !slices.Equal(here, table) || len(path) != 1 {
			continue
		}
		v := e.Value().Raw
		if v.Length == 0 { // an array or an inline table: no account key is one
			continue
		}
		s := keySpan{line: bytes.LastIndexByte(data[:first], '\n') + 1, start: int(v.Offset), end: int(v.Offset + v.Length)}
		spans[path[0]], last = s, s.end
	}
	return spans, last
}

// quoted is s as a TOML basic string. Values set here hold no control character.
func quoted(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}
