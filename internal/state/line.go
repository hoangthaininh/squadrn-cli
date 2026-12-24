package state

import (
	"bytes"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

// AppendLine appends text to the file at path, creating it when missing, and records it in
// the manifest by its text, not by a backup: the user keeps editing a file such as
// ~/.zshrc, and uninstall removes only what squadrn added (ADR-0024). A link is written
// through, as dotfile managers link these files. Text already in the file is not added
// again, and the call reports whether it wrote. Each text has its own entry, so a second
// line in the same file, as after init with another shim folder, is removed too.
//
// It saves m before it writes the file: after a crash in between, the manifest names a line
// that is not there, which uninstall passes over and the next call adds, never a line in the
// file that uninstall does not know (INV-5).
func AppendLine(m *Manifest, path, text string) (bool, error) {
	target := path
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		target = resolved
	}
	old, mode, err := readWithMode(target)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		old, mode = nil, 0o644
	case err != nil:
		return false, readErr(path, err)
	}
	if bytes.Contains(old, []byte(text)) {
		return false, nil
	}
	data := bytes.Clone(old)
	if len(data) > 0 && data[len(data)-1] != '\n' {
		data = append(data, '\n')
	}
	if len(data) > 0 {
		data = append(data, '\n')
	}
	data = append(data, text...)
	e := Entry{Path: filepath.Clean(path), Action: EntryCreated, After: hashOf(data), Line: text}
	if old != nil {
		e.Action, e.Before = EntryModified, hashOf(old)
	}
	recorded := slices.Clone(m.Entries)
	if i := m.lineIndex(e.Path, text); i >= 0 {
		m.Entries[i] = e
	} else {
		m.Entries = append(m.Entries, e)
	}
	if err := m.Save(); err != nil {
		m.Entries = recorded
		return false, err
	}
	if err := writeUnchanged(path, target, old, data, mode); err != nil {
		m.Entries = recorded
		_ = m.Save() // the entry left when this fails too names a line that is not there
		return false, err
	}
	return true, nil
}

// writeUnchanged writes data to target, the file path leads to, unless it no longer holds
// old (nil: absent), as when an editor saved it meanwhile.
func writeUnchanged(path, target string, old, data []byte, mode fs.FileMode) error {
	cur, _, err := readWithMode(target)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return readErr(path, err)
	}
	if (err == nil) != (old != nil) || !bytes.Equal(cur, old) {
		return msg.New("state.file_changed", map[string]string{"path": path})
	}
	return WriteAtomic(target, data, mode)
}

// lineIndex is the entry of text appended to the file at path, or -1.
func (m *Manifest) lineIndex(path, text string) int {
	return slices.IndexFunc(m.Entries, func(e Entry) bool { return e.Path == path && e.JSONKey == "" && e.Line == text })
}

// RecordKey records that squadrn set key of the file at path to value, a JSON encoding,
// outside Apply: sqd ide edits editor settings, which hold comments, with its own editor.
// The key is the setting's name as written, such as "claudeCode.claudeProcessWrapper".
func (m *Manifest) RecordKey(path, key string, value []byte) {
	m.recordKey(filepath.Clean(path), Key{Name: key, After: valueHash(decodeValue(value))})
}

// ForgetKey drops the record of key of the file at path, once squadrn removed it.
func (m *Manifest) ForgetKey(path, key string) {
	m.recordKey(filepath.Clean(path), Key{Name: key})
}

// RecordedKey returns the entry of key of the file at path, if squadrn set it.
func (m *Manifest) RecordedKey(path, key string) (Entry, bool) {
	return m.keyEntry(filepath.Clean(path), key)
}

// ValueHash is the hash the manifest records for value, a JSON encoding.
func ValueHash(value []byte) string { return valueHash(decodeValue(value)) }
