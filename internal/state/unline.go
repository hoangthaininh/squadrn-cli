package state

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

// LineRemoval takes the text AppendLine added back out of a file, for self uninstall.
type LineRemoval struct {
	Entry  Entry
	Found  bool // the file still holds the text; otherwise there is nothing to take out
	Delete bool // squadrn created the file and nothing else is left in it
	target string
	before string // hash of the file when planned
	data   []byte
	mode   fs.FileMode
}

// PlanLineRemovals plans taking every appended text of entries back out, in the order Do
// must run them: per file, the text appended last first, each planned on the content the one
// before leaves, so the file comes back as it was when nobody edited it since.
func PlanLineRemovals(entries []Entry) ([]LineRemoval, error) {
	var paths []string
	byPath := map[string][]Entry{}
	for _, e := range entries {
		if _, ok := byPath[e.Path]; !ok {
			paths = append(paths, e.Path)
		}
		byPath[e.Path] = append(byPath[e.Path], e)
	}
	var out []LineRemoval
	for _, path := range paths {
		target := path
		if resolved, err := filepath.EvalSymlinks(path); err == nil {
			target = resolved
		}
		data, mode, err := readWithMode(target)
		missing := errors.Is(err, fs.ErrNotExist)
		if err != nil && !missing {
			return nil, readErr(path, err)
		}
		for _, e := range latestFirst(byPath[path]) {
			u := LineRemoval{Entry: e, target: target}
			if !missing {
				u = removeLine(e, target, data, mode)
				if u.Found {
					data = u.data
				}
			}
			out = append(out, u)
		}
	}
	return out, nil
}

// latestFirst orders the entries of one file from the text appended last: an entry whose
// file hash after the append is another one's hash before came first.
func latestFirst(entries []Entry) []Entry {
	rest := slices.Clone(entries)
	var out []Entry
	for len(rest) > 0 {
		i := slices.IndexFunc(rest, func(e Entry) bool {
			return !slices.ContainsFunc(rest, func(f Entry) bool { return f.Line != e.Line && f.Before == e.After })
		})
		if i < 0 {
			i = 0 // edited since in a way that hides the order: any order still removes them
		}
		out = append(out, rest[i])
		rest = slices.Delete(rest, i, i+1)
	}
	return out
}

// PlanLineRemoval works out the file at e.Path without e.Line and the blank line AppendLine
// put before it. Of the two ways AppendLine can have joined the text, it picks the one that
// gives back the file as it was, by its hash; edits made since stay either way.
func PlanLineRemoval(e Entry) (LineRemoval, error) {
	us, err := PlanLineRemovals([]Entry{e})
	if err != nil {
		return LineRemoval{Entry: e}, err
	}
	return us[0], nil
}

// removeLine plans taking e.Line out of data, the content of target.
func removeLine(e Entry, target string, data []byte, mode fs.FileMode) LineRemoval {
	u := LineRemoval{Entry: e, target: target}
	i := bytes.LastIndex(data, []byte(e.Line))
	if e.Line == "" || i < 0 {
		return u
	}
	head, tail := data[:i], data[i+len(e.Line):]
	join := func(n int) []byte { return slices.Concat(head[:len(head)-n], tail) }
	out := join(0)
	switch {
	case bytes.HasSuffix(head, []byte("\n\n")) && hashOf(join(2)) == e.Before:
		out = join(2) // AppendLine ended an unterminated last line, then left a blank one
	case bytes.HasSuffix(head, []byte("\n\n")):
		out = join(1)
	case bytes.Equal(head, []byte("\n")):
		out = join(1)
	}
	u.Found, u.data, u.mode, u.before = true, out, mode, hashOf(data)
	u.Delete = e.Action == EntryCreated && len(out) == 0
	return u
}

// Do writes the file planned, or deletes it, then drops the entry from m; the caller saves m.
// A file saved since the plan was made is left alone with state.file_changed.
func (u LineRemoval) Do(m *Manifest) error {
	if u.Found {
		cur, _, err := readWithMode(u.target)
		if err != nil {
			return readErr(u.Entry.Path, err)
		}
		if hashOf(cur) != u.before {
			return msg.New("state.file_changed", map[string]string{"path": u.Entry.Path})
		}
		if u.Delete {
			if err := os.Remove(u.target); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return deleteErr(u.Entry.Path, err)
			}
		} else if err := WriteAtomic(u.target, u.data, u.mode); err != nil {
			return err
		}
	}
	if i := m.lineIndex(filepath.Clean(u.Entry.Path), u.Entry.Line); i >= 0 {
		m.Entries = slices.Delete(m.Entries, i, i+1)
	}
	return nil
}
