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

// PlanLineRemoval works out the file at e.Path without e.Line and the blank line AppendLine
// put before it. Of the two ways AppendLine can have joined the text, it picks the one that
// gives back the file as it was, by its hash; edits made since stay either way.
func PlanLineRemoval(e Entry) (LineRemoval, error) {
	u := LineRemoval{Entry: e, target: e.Path}
	if resolved, err := filepath.EvalSymlinks(e.Path); err == nil {
		u.target = resolved
	}
	data, mode, err := readWithMode(u.target)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return u, nil
	case err != nil:
		return u, readErr(e.Path, err)
	}
	i := bytes.LastIndex(data, []byte(e.Line))
	if e.Line == "" || i < 0 {
		return u, nil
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
	return u, nil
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
	if i := m.index(filepath.Clean(u.Entry.Path)); i >= 0 {
		m.Entries = slices.Delete(m.Entries, i, i+1)
	}
	return nil
}
