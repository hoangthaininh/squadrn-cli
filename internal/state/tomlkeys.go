package state

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"github.com/pelletier/go-toml/v2/unstable"
)

// keyDoc is a file squadrn merges its keys into, whose other content the user and the agent
// own.
type keyDoc interface {
	state(key string) keyState
	put(key string, value []byte) // value is JSON
	drop(key string)
	encode() []byte
	// blank reports whether nothing is left but what squadrn writes around its keys.
	blank() bool
	// ok is false when an edit could not be made safely; the file is then left as it is.
	ok() bool
}

func (d jsonDoc) blank() bool { return len(d) == 0 }
func (d jsonDoc) ok() bool    { return true }

func isTOML(path string) bool { return filepath.Ext(path) == ".toml" }

func openDoc(path string, data []byte) (keyDoc, error) {
	if !isTOML(path) {
		return parseDoc(data)
	}
	d, err := parseTOML(data)
	if err != nil {
		return nil, err // not d, which as a keyDoc would no longer be nil
	}
	return d, nil
}

// tomlDoc is a TOML file edited as text, so comments, order and layout stay: a key squadrn
// writes is a string, number or boolean on a line of its own. Each edit is read back and must
// hold exactly the old values and the change (ADR 0071).
type tomlDoc struct {
	text   []byte
	values map[string]any
	failed bool
}

func parseTOML(data []byte) (*tomlDoc, error) {
	d := &tomlDoc{text: bytes.Clone(data)}
	if err := toml.Unmarshal(data, &d.values); err != nil {
		return nil, err
	}
	if d.values == nil {
		d.values = map[string]any{}
	}
	return d, nil
}

func (d *tomlDoc) ok() bool       { return !d.failed }
func (d *tomlDoc) encode() []byte { return d.text }

func (d *tomlDoc) state(key string) keyState {
	v, present, ok := jsonDoc(d.values).lookup(key)
	switch {
	case !ok:
		return keyState{}
	case !present:
		return keyState{owned: true}
	}
	text, err := json.Marshal(v)
	if err != nil {
		text = fmt.Append(nil, v) // nan and inf, which JSON does not have
	}
	return keyState{present: true, hash: hashOf(canonical(text)), owned: true}
}

func (d *tomlDoc) put(key string, value []byte) {
	path := strings.Split(key, ".")
	want := cloneTables(d.values)
	jsonDoc(want).set(key, tomlValue(value))
	literal := string(canonical(value)) // a JSON string, number or boolean is TOML too
	s := scanTOML(d.text)
	if i := s.key(path); i >= 0 {
		start, end, ok := valueSpan(d.text, s.keys[i].end)
		if !ok {
			d.failed = true
			return
		}
		d.accept(splice(d.text, start, end, literal), want)
		return
	}
	line := path[len(path)-1] + " = " + literal + "\n"
	table := path[:len(path)-1]
	if len(table) == 0 {
		at := 0 // above the first key of the file, which no array or string can hold
		if i := slices.IndexFunc(s.keys, func(k tomlKey) bool { return k.table < 0 }); i >= 0 {
			at = lineStart(d.text, s.keys[i].start)
		}
		d.accept(splice(d.text, at, at, line), want)
		return
	}
	if i := s.table(table); i >= 0 {
		at := lineEnd(d.text, s.tables[i].start)
		if at > 0 && d.text[at-1] != '\n' {
			line = "\n" + line
		}
		d.accept(splice(d.text, at, at, line), want)
		return
	}
	text := bytes.TrimRight(d.text, "\n")
	if len(text) > 0 {
		text = append(bytes.Clone(text), "\n\n"...)
	}
	d.accept(append(text, "["+strings.Join(table, ".")+"]\n"+line...), want)
}

// drop takes the line of key out, and the header of its table when nothing else is under it.
func (d *tomlDoc) drop(key string) {
	path := strings.Split(key, ".")
	want := cloneTables(d.values)
	jsonDoc(want).remove(key)
	s := scanTOML(d.text)
	i := s.key(path)
	if i < 0 {
		d.failed = true
		return
	}
	if _, _, ok := valueSpan(d.text, s.keys[i].end); !ok {
		d.failed = true
		return
	}
	k := s.keys[i]
	text := splice(d.text, lineStart(d.text, k.start), lineEnd(d.text, k.start), "")
	if s = scanTOML(text); k.table >= 0 && k.table < len(s.tables) {
		start := lineStart(text, s.tables[k.table].start)
		end := len(text)
		if k.table+1 < len(s.tables) {
			end = lineStart(text, s.tables[k.table+1].start)
			for end > start { // a comment right above the next header is that table's
				above := lineStart(text, end-1)
				if above <= start || !bytes.HasPrefix(bytes.TrimSpace(text[above:end]), []byte("#")) {
					break
				}
				end = above
			}
		}
		if body := text[lineEnd(text, start):end]; len(bytes.TrimSpace(body)) == 0 {
			text = splice(text, start, end, "")
			if end >= len(text) {
				text = append(bytes.TrimRight(text, "\n"), '\n')
			}
		}
	}
	d.accept(text, want)
}

// accept takes text as the new document when it holds exactly want.
func (d *tomlDoc) accept(text []byte, want map[string]any) {
	next, err := parseTOML(text)
	if err != nil || !reflect.DeepEqual(withoutEmpty(next.values), withoutEmpty(want)) {
		d.failed = true
		return
	}
	d.text, d.values = next.text, next.values
}

// ownComments start the comment lines squadrn writes into a file it creates; they go once
// its keys are gone.
var ownComments = []string{"# Managed by squadrn.", "# Credentials stay in auth.json under this CODEX_HOME"}

// dropComments takes squadrn's comment lines out.
func (d *tomlDoc) dropComments() {
	var out []byte
	for _, line := range bytes.SplitAfter(d.text, []byte("\n")) {
		if !slices.ContainsFunc(ownComments, func(c string) bool { return bytes.HasPrefix(line, []byte(c)) }) {
			out = append(out, line...)
		}
	}
	d.accept(bytes.TrimLeft(out, "\n"), d.values)
}

func (d *tomlDoc) blank() bool { return len(bytes.TrimSpace(d.text)) == 0 }

// tomlScan is where the keys and the table headers of a document are.
type tomlScan struct {
	keys   []tomlKey
	tables []tomlTable
}

type tomlKey struct {
	path       []string // with the path of its table
	start, end int      // the key as written, from its first part to its last
	table      int      // index in tables; -1 above the first header
}

type tomlTable struct {
	path  []string
	start int // the first part of the header's name
	array bool
}

func (s tomlScan) key(path []string) int {
	return slices.IndexFunc(s.keys, func(k tomlKey) bool { return slices.Equal(k.path, path) })
}

func (s tomlScan) table(path []string) int {
	return slices.IndexFunc(s.tables, func(t tomlTable) bool { return !t.array && slices.Equal(t.path, path) })
}

// scanTOML scans a document that has parsed, so the parser cannot fail here; what looks like
// a header or a key inside a multi-line string or an array is neither to it.
func scanTOML(text []byte) tomlScan {
	var s tomlScan
	var p unstable.Parser
	p.Reset(text)
	for p.NextExpression() {
		e := p.Expression()
		if e.Kind != unstable.KeyValue && e.Kind != unstable.Table && e.Kind != unstable.ArrayTable {
			continue
		}
		var path []string
		start, end := -1, 0
		for it := e.Key(); it.Next(); {
			raw := it.Node().Raw
			if start < 0 {
				start = int(raw.Offset)
			}
			end = int(raw.Offset + raw.Length)
			path = append(path, string(it.Node().Data))
		}
		if e.Kind != unstable.KeyValue {
			s.tables = append(s.tables, tomlTable{path: path, start: start, array: e.Kind == unstable.ArrayTable})
			continue
		}
		table := len(s.tables) - 1
		if table >= 0 {
			if s.tables[table].array {
				continue // one of several tables of the same name; squadrn writes none
			}
			path = append(slices.Clone(s.tables[table].path), path...)
		}
		s.keys = append(s.keys, tomlKey{path: path, start: start, end: end, table: table})
	}
	return s
}

// valueSpan finds the value after the key that ends at i, when it is of the kind squadrn
// writes: a string between single quote marks, a number or a boolean.
func valueSpan(text []byte, i int) (start, end int, ok bool) {
	skip := func() {
		for i < len(text) && (text[i] == ' ' || text[i] == '\t') {
			i++
		}
	}
	skip()
	if i >= len(text) || text[i] != '=' {
		return 0, 0, false
	}
	i++
	skip()
	if i >= len(text) {
		return 0, 0, false
	}
	start = i
	switch q := text[i]; q {
	case '"', '\'':
		if bytes.HasPrefix(text[i:], []byte{q, q, q}) {
			return 0, 0, false
		}
		for i++; i < len(text) && text[i] != q; i++ {
			if text[i] == '\\' && q == '"' {
				i++
			}
		}
		return start, i + 1, i < len(text)
	case '[', '{':
		return 0, 0, false
	}
	for i < len(text) && !bytes.ContainsRune([]byte(" \t\r\n#"), rune(text[i])) {
		i++
	}
	return start, i, true
}

func lineStart(text []byte, i int) int { return bytes.LastIndexByte(text[:i], '\n') + 1 }

// lineEnd is the start of the line after the one i is in.
func lineEnd(text []byte, i int) int {
	if n := bytes.IndexByte(text[i:], '\n'); n >= 0 {
		return i + n + 1
	}
	return len(text)
}

func splice(text []byte, start, end int, with string) []byte {
	return slices.Concat(text[:start], []byte(with), text[end:])
}

// tomlValue is a JSON value as go-toml decodes the same value.
func tomlValue(value []byte) any {
	var out struct{ V any }
	if err := toml.Unmarshal([]byte("V = "+string(canonical(value))), &out); err != nil {
		panic("state: a planned TOML value is invalid: " + err.Error()) // adapters marshal it
	}
	return out.V
}

func cloneTables(m map[string]any) map[string]any {
	out := maps.Clone(m)
	for k, v := range out {
		if t, ok := v.(map[string]any); ok {
			out[k] = cloneTables(t)
		}
	}
	return out
}

// withoutEmpty leaves out tables with nothing in them: a header kept for its comments is as
// good as none.
func withoutEmpty(m map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range m {
		if t, ok := v.(map[string]any); ok {
			if t = withoutEmpty(t); len(t) == 0 {
				continue
			}
			v = t
		}
		out[k] = v
	}
	return out
}
