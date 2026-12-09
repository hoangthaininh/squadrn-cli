package profile

import (
	"cmp"
	"errors"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"strings"

	toml "github.com/pelletier/go-toml/v2"
	"github.com/pelletier/go-toml/v2/unstable"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

// Load reads and validates the profile at path; home expands "~" in workspace directories.
// A rule violation returns a *ValidationError holding every problem, not only the first.
func Load(path, home string) (*Profile, error) {
	data, err := os.ReadFile(path) //nolint:gosec // the profile path is the user's own configuration
	if errors.Is(err, fs.ErrNotExist) {
		return nil, msg.New("profile.not_found", map[string]string{"path": path})
	}
	if err != nil {
		return nil, readErr(path, err)
	}
	return parse(data, home, nil)
}

// parse decodes and validates a profile document. files, when not nil, are the paths of the
// commit the document comes from, and a policy must be one of them.
func parse(data []byte, home string, files map[string]bool) (*Profile, error) {
	var raw map[string]any
	if err := toml.Unmarshal(data, &raw); err != nil {
		var de *toml.DecodeError
		if !errors.As(err, &de) {
			return nil, msg.New("internal.unexpected", map[string]string{"summary": err.Error()})
		}
		// The decoder stops at the first syntax error, so it is the only problem reported.
		line, column := de.Position()
		return nil, &ValidationError{Problems: []Problem{{
			Path: keyPath(de.Key()),
			Message: msg.Text("profile.problem.syntax", map[string]string{
				"line":   strconv.Itoa(line),
				"column": strconv.Itoa(column),
				"reason": strings.TrimPrefix(de.Error(), "toml: "),
			}),
		}}}
	}
	d := &decoder{data: data, home: home, files: files}
	p := d.profile(raw)
	if len(d.problems) > 0 {
		sortProblems(d.problems)
		return nil, &ValidationError{Problems: d.problems}
	}
	return p, nil
}

// sortProblems orders problems by path, then by message, as ValidationError promises.
func sortProblems(problems []Problem) {
	slices.SortFunc(problems, func(a, b Problem) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Message, b.Message))
	})
}

// decoder turns the generic TOML tree into a Profile, collecting every problem on the way.
type decoder struct {
	data     []byte
	home     string
	files    map[string]bool // the commit's paths; nil when there is no commit to check
	problems []Problem
	lines    map[string]int // first line of each key path, computed on the first unknown key
}

// keyPath joins key parts into a Problem.Path. Table names are user input, so control
// characters are escaped here, once, for every consumer of the path.
func keyPath(parts []string) string {
	return msg.Escape(strings.Join(parts, "."))
}

func join(path []string, key string) []string {
	return append(slices.Clip(path), key)
}

// item is the path of element i of the list under key, such as "allow[2]", so a problem
// names the entry to fix.
func item(path []string, key string, i int) []string {
	return join(path, key+"["+strconv.Itoa(i)+"]")
}

func (d *decoder) add(path []string, message string) {
	d.problems = append(d.problems, Problem{Path: keyPath(path), Message: message})
}

// table returns v as a table, or reports that it must be one.
func (d *decoder) table(path []string, v any) (map[string]any, bool) {
	m, ok := v.(map[string]any)
	if !ok {
		d.add(path, msg.Text("profile.problem.not_table", nil))
	}
	return m, ok
}

// known reports every key of m outside allowed, with the line it is on.
func (d *decoder) known(path []string, m map[string]any, allowed ...string) {
	for k := range m {
		if !slices.Contains(allowed, k) {
			d.unknown(join(path, k))
		}
	}
}

func (d *decoder) unknown(path []string) {
	if d.lines == nil {
		d.lines = keyLines(d.data)
	}
	d.add(path, msg.Text("profile.problem.unknown_key", map[string]string{
		"line": strconv.Itoa(d.lines[strings.Join(path, "\x00")]),
	}))
}

// str returns m[key] as a string; present is false when the key is absent or not a string,
// the latter reported.
func (d *decoder) str(path []string, m map[string]any, key string) (s string, present bool) {
	v, ok := m[key]
	if !ok {
		return "", false
	}
	s, ok = v.(string)
	if !ok {
		d.add(join(path, key), msg.Text("profile.problem.not_string", nil))
	}
	return s, ok
}

// required is str that also reports a missing key.
func (d *decoder) required(path []string, m map[string]any, key string) (string, bool) {
	if _, ok := m[key]; !ok {
		d.add(join(path, key), msg.Text("profile.problem.required", nil))
		return "", false
	}
	return d.str(path, m, key)
}

func (d *decoder) boolean(path []string, m map[string]any, key string) bool {
	v, ok := m[key]
	if !ok {
		return false
	}
	b, ok := v.(bool)
	if !ok {
		d.add(join(path, key), msg.Text("profile.problem.not_bool", nil))
	}
	return b
}

func (d *decoder) list(path []string, m map[string]any, key string) []string {
	v, ok := m[key]
	if !ok {
		return nil
	}
	items, ok := v.([]any)
	out := make([]string, 0, len(items))
	for _, item := range items {
		s, isString := item.(string)
		if !isString {
			ok = false
			break
		}
		out = append(out, s)
	}
	if !ok {
		d.add(join(path, key), msg.Text("profile.problem.not_list", nil))
		return nil
	}
	return out
}

// keyLines maps each key path, parts joined with NUL, to the line where it first appears.
// The document already decoded, so the parser cannot fail here.
func keyLines(data []byte) map[string]int {
	lines := map[string]int{}
	var p unstable.Parser
	p.Reset(data)
	var prefix []string
	record := func(path []string, n *unstable.Node) {
		k := strings.Join(path, "\x00")
		if _, ok := lines[k]; !ok {
			lines[k] = p.Shape(n.Raw).Start.Line
		}
	}
	var keyValue func(prefix []string, kv *unstable.Node)
	keyValue = func(prefix []string, kv *unstable.Node) {
		path := slices.Clip(prefix)
		for it := kv.Key(); it.Next(); {
			path = append(path, string(it.Node().Data))
			record(path, it.Node())
		}
		if v := kv.Value(); v.Kind == unstable.InlineTable {
			for it := v.Children(); it.Next(); {
				keyValue(path, it.Node())
			}
		}
	}
	for p.NextExpression() {
		e := p.Expression()
		switch e.Kind {
		case unstable.Table, unstable.ArrayTable:
			prefix = nil
			for it := e.Key(); it.Next(); {
				prefix = append(prefix, string(it.Node().Data))
				record(prefix, it.Node())
			}
		case unstable.KeyValue:
			keyValue(prefix, e)
		}
	}
	return lines
}
