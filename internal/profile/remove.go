package profile

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2/unstable"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// Removal is a change to a profile, worked out and checked but not written: tables taken out,
// or keys of a table set.
type Removal struct {
	Old, New []byte
	path     string
	target   string // the file path leads to
	mode     fs.FileMode
}

// PlanRemoval works out the profile at path without the tables named, each with the tables
// under it, and keeps every other line as it is, comments included. expect makes the same
// change to the profile as read; a result that does not read as exactly that is
// profile.not_removable, so a form this code does not know is refused, never damaged.
func PlanRemoval(path string, tables [][]string, expect func(*Profile), getenv func(string) string) (Removal, error) {
	r, err := planChange(path, func(data []byte) []byte { return without(data, tables) }, expect, getenv)
	if errors.Is(err, errOtherResult) {
		return Removal{}, msg.New("profile.not_removable", map[string]string{"table": strings.Join(tables[0], "."), "path": path})
	}
	return r, err
}

// errOtherResult is a changed profile that does not read as what was expected of it.
var errOtherResult = errors.New("the changed profile reads differently than expected")

// planChange reads the profile at path, changes its text and checks that the result reads as
// the profile that was read and changed by expect.
func planChange(path string, change func([]byte) []byte, expect func(*Profile), getenv func(string) string) (Removal, error) {
	home, err := xdg.Home(getenv)
	if err != nil {
		return Removal{}, msg.New("state.no_home", nil)
	}
	target, err := filepath.EvalSymlinks(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Removal{}, msg.New("profile.not_found", map[string]string{"path": path})
	}
	if err != nil {
		return Removal{}, readErr(path, err)
	}
	old, mode, err := readWithMode(target)
	if err != nil {
		return Removal{}, readErr(path, err)
	}
	want, err := parse(old, home, nil)
	if err != nil {
		return Removal{}, err
	}
	expect(want)
	r := Removal{Old: old, New: change(old), path: path, target: target, mode: mode}
	if got, err := parse(r.New, home, nil); err != nil || !sameProfile(got, want) {
		return Removal{}, errOtherResult
	}
	return r, nil
}

// Write replaces the profile with New, atomically and through a link; a file saved since the
// removal was planned is left as it is, with state.file_changed.
func (r Removal) Write() error {
	now, err := os.ReadFile(r.target)
	if err != nil {
		return readErr(r.path, err)
	}
	if !bytes.Equal(now, r.Old) {
		return msg.New("state.file_changed", map[string]string{"path": r.path})
	}
	return state.WriteAtomic(r.target, r.New, r.mode)
}

// HasDefaultTier reports whether the tier table of plan in data is the one account add wrote,
// unedited.
func HasDefaultTier(data []byte, plan string) bool {
	table := []string{"tier", "claude", plan}
	gone, lines := cutLines(data, [][]string{table})
	var text []string
	for i, line := range lines {
		if s := strings.TrimSpace(line); gone[i] && s != "" {
			text = append(text, s)
		}
	}
	return slices.Equal(text, strings.Split(strings.TrimSpace(TierTable(plan)), "\n"))
}

// sameProfile compares two profiles, an empty map being the same as none.
func sameProfile(a, b *Profile) bool {
	norm := func(p Profile) Profile {
		if len(p.Accounts) == 0 {
			p.Accounts = nil
		}
		if len(p.Workspaces) == 0 {
			p.Workspaces = nil
		}
		if len(p.Tiers.Claude) == 0 {
			p.Tiers.Claude = nil
		}
		return p
	}
	return reflect.DeepEqual(norm(*a), norm(*b))
}

// without is data with the lines cutLines marks taken out.
func without(data []byte, tables [][]string) []byte {
	gone, lines := cutLines(data, tables)
	var kept []string
	for i, line := range lines {
		if !gone[i] {
			kept = append(kept, line)
		}
	}
	if n := len(lines); n > 0 && gone[n-1] {
		// The end of the file went, and with it the blank line that set it apart.
		for len(kept) > 0 && strings.TrimSpace(kept[len(kept)-1]) == "" {
			kept = kept[:len(kept)-1]
		}
	}
	return []byte(strings.Join(kept, ""))
}

// commentedTable is a table header written as a comment, as workspace add writes the gate.
var commentedTable = regexp.MustCompile(`^\s*#\s*\[([^\[\]]+)\]`)

// cutLines returns the lines of data and which of them belong to tables: each header and its
// keys, the comment right above the header, the comments right after the keys, a table of the
// same name written as a comment, and the blank lines after all that. A comment set apart by
// blank lines, such as the title of a section, stays.
func cutLines(data []byte, tables [][]string) (gone []bool, lines []string) {
	lines = strings.SplitAfter(string(data), "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	gone = make([]bool, len(lines))
	blank := func(i int) bool { return strings.TrimSpace(lines[i]) == "" }
	comment := func(i int) bool { return strings.HasPrefix(strings.TrimSpace(lines[i]), "#") }
	under := func(path []string) bool {
		return slices.ContainsFunc(tables, func(t []string) bool { return len(path) >= len(t) && slices.Equal(path[:len(t)], t) })
	}
	named := func(i int) (path []string, ok bool) {
		m := commentedTable.FindStringSubmatch(lines[i])
		if m == nil {
			return nil, false
		}
		for _, part := range strings.Split(m[1], ".") {
			path = append(path, strings.Trim(strings.TrimSpace(part), `"'`))
		}
		return path, true
	}
	// top is the first line of the comment right above header line i. A commented table there
	// is the tail of the table before, and a #: line is a directive to editors.
	top := func(i int) int {
		first := i
		for first > 0 && comment(first-1) && !strings.HasPrefix(strings.TrimSpace(lines[first-1]), "#:") {
			first--
		}
		for j := first; j < i; j++ {
			if _, ok := named(j); ok {
				return i
			}
		}
		return first
	}
	heads := tableHeaders(data)
	for n, h := range heads {
		if !under(h.path) {
			continue
		}
		next := len(lines)
		if n+1 < len(heads) {
			next = top(heads[n+1].line)
		}
		end := next // past the last key: what follows is blank or a comment
		for end > h.line+1 && (blank(end-1) || comment(end-1)) {
			end--
		}
		for end < next && comment(end) {
			if path, ok := named(end); ok && !under(path) {
				break
			}
			end++
		}
		for i := top(h.line); i < end; i++ {
			gone[i] = true
		}
		ours := false // inside a commented table that goes; it ends at a blank line or the next one
		for i := end; i < next; i++ {
			if path, ok := named(i); ok {
				ours = under(path)
			} else if blank(i) {
				ours = false
			}
			gone[i] = ours
		}
	}
	for i := 1; i < len(lines); i++ {
		if blank(i) && gone[i-1] {
			gone[i] = true
		}
	}
	return gone, lines
}

type tableHeader struct {
	path []string
	line int // from 0
}

// tableHeaders lists the [table] headers of data in order. The document already parsed, so
// the parser cannot fail here; a bracket inside a multi-line string is not a header to it.
func tableHeaders(data []byte) []tableHeader {
	var out []tableHeader
	var p unstable.Parser
	p.Reset(data)
	for p.NextExpression() {
		e := p.Expression()
		if e.Kind != unstable.Table && e.Kind != unstable.ArrayTable {
			continue
		}
		h := tableHeader{line: -1}
		for it := e.Key(); it.Next(); {
			if h.line < 0 {
				h.line = p.Shape(it.Node().Raw).Start.Line - 1
			}
			h.path = append(h.path, string(it.Node().Data))
		}
		out = append(out, h)
	}
	return out
}
