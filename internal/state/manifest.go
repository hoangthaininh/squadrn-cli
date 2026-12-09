package state

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

// EntryAction records whether squadrn created a file or modified one that existed.
type EntryAction string

// Entry actions.
const (
	EntryCreated  EntryAction = "created"
	EntryModified EntryAction = "modified"
)

// Entry is one managed file. Before, Backup and Action describe the state before squadrn
// first touched it, which uninstall restores; After is the hash squadrn last wrote.
type Entry struct {
	Path    string      `json:"path"`
	JSONKey string      `json:"json_key,omitempty"`
	Action  EntryAction `json:"action"`
	Before  string      `json:"before,omitempty"` // "sha256:<hex>"; empty: did not exist
	After   string      `json:"after,omitempty"`  // empty: squadrn deleted it
	Backup  string      `json:"backup,omitempty"` // copy of the Before content
	// Line is the text squadrn appended to a file the user owns, such as the PATH line in a
	// shell's startup file: uninstall removes this text and keeps the rest of the file.
	Line string `json:"line,omitempty"`
}

// Manifest lists every file squadrn created or modified (manifest.json in the state dir).
type Manifest struct {
	dir     string
	Entries []Entry
}

type manifestFormat struct {
	Schema  int     `json:"schema_version"`
	Entries []Entry `json:"entries"`
}

// LoadManifest reads the manifest of stateDir; a missing file is an empty manifest.
func LoadManifest(stateDir string) (*Manifest, error) {
	m := &Manifest{dir: stateDir}
	path := filepath.Join(stateDir, manifestFile)
	b, err := os.ReadFile(path) //nolint:gosec // the manifest lives in squadrn's own state directory
	if errors.Is(err, fs.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return nil, readErr(path, err)
	}
	var mf manifestFormat
	if err := decodeStrict(b, &mf); err != nil || mf.Schema != stateSchema {
		return nil, invalid(path)
	}
	seen := make(map[[3]string]bool, len(mf.Entries))
	for _, e := range mf.Entries {
		key := [3]string{e.Path, e.JSONKey, e.Line}
		if !validEntry(stateDir, e) || seen[key] {
			return nil, invalid(path)
		}
		seen[key] = true
	}
	m.Entries = mf.Entries
	return m, nil
}

// Save writes the manifest atomically, entries sorted by path so equal manifests are
// byte-identical (INV-4).
func (m *Manifest) Save() error {
	slices.SortFunc(m.Entries, func(a, b Entry) int {
		if c := strings.Compare(a.Path, b.Path); c != 0 {
			return c
		}
		if c := strings.Compare(a.JSONKey, b.JSONKey); c != 0 {
			return c
		}
		return strings.Compare(a.Line, b.Line)
	})
	entries := m.Entries
	if entries == nil {
		entries = []Entry{} // one spelling for an empty manifest
	}
	b, err := json.MarshalIndent(manifestFormat{Schema: stateSchema, Entries: entries}, "", "  ")
	if err != nil {
		return err
	}
	if err := mkdirAll(m.dir, dirMode); err != nil {
		return err
	}
	return WriteAtomic(filepath.Join(m.dir, manifestFile), append(b, '\n'), privateMode)
}

func (m *Manifest) index(path string) int {
	return slices.IndexFunc(m.Entries, func(e Entry) bool { return e.Path == path && e.JSONKey == "" && e.Line == "" })
}

func (m *Manifest) entry(path string) Entry {
	if i := m.index(path); i >= 0 {
		return m.Entries[i]
	}
	return Entry{}
}

func (m *Manifest) keyIndex(path, key string) int {
	return slices.IndexFunc(m.Entries, func(e Entry) bool { return e.Path == path && e.JSONKey == key })
}

func (m *Manifest) keyEntry(path, key string) (Entry, bool) {
	if i := m.keyIndex(path, key); i >= 0 {
		return m.Entries[i], true
	}
	return Entry{}, false
}

// record folds one applied change into the manifest, keeping the original before-state. A
// change of JSON keys records each key and never the file, which the user and the agent
// also write: a key squadrn wrote is always one it created, since it never overwrites a
// value it did not write.
func (m *Manifest) record(c step) {
	if len(c.Keys) > 0 {
		for _, k := range c.Keys {
			m.recordKey(c.Path, k)
		}
		return
	}
	i := m.index(c.Path)
	switch {
	case i >= 0 && c.After == "" && m.Entries[i].Action == EntryCreated,
		i >= 0 && m.Entries[i].Action == EntryModified && c.After == m.Entries[i].Before:
		m.Entries = slices.Delete(m.Entries, i, i+1) // back to the state before squadrn
	case i >= 0:
		m.Entries[i].After = c.After
	case c.After == "" && c.Backup == "":
		// a delete with no backup removed nothing the user owned: the file was absent, or
		// held squadrn's own content and its entry is already gone (a repeated record)
	case c.Before == "":
		m.Entries = append(m.Entries, Entry{Path: c.Path, Action: EntryCreated, After: c.After})
	default:
		m.Entries = append(m.Entries, Entry{Path: c.Path, Action: EntryModified, Before: c.Before, After: c.After, Backup: c.Backup})
	}
}

func (m *Manifest) recordKey(path string, k Key) {
	i := m.keyIndex(path, k.Name)
	switch {
	case k.After == "" && i >= 0:
		m.Entries = slices.Delete(m.Entries, i, i+1)
	case k.After == "":
	case i >= 0:
		m.Entries[i].After = k.After
	default:
		m.Entries = append(m.Entries, Entry{Path: path, JSONKey: k.Name, Action: EntryCreated, After: k.After})
	}
}

// validEntry checks an entry the way record writes it: uninstall restores from Backup, so a
// damaged manifest must not point it outside squadrn's backups.
func validEntry(stateDir string, e Entry) bool {
	if !cleanAbs(e.Path) || !validHash(e.Before) || !validHash(e.After) ||
		e.Backup != "" && !underBackups(stateDir, e.Backup) {
		return false
	}
	switch e.Action {
	case EntryCreated:
		return e.Before == "" && e.Backup == ""
	case EntryModified:
		return e.Before != ""
	}
	return false
}

// cleanAbs reports whether p is absolute and clean, the only form Apply records: "/a/../b"
// or "/a//b" would escape the backups directory or slip past the duplicate check.
func cleanAbs(p string) bool { return filepath.IsAbs(p) && filepath.Clean(p) == p }

// underBackups reports whether p is a clean path under the backups directory of stateDir.
func underBackups(stateDir, p string) bool {
	return cleanAbs(p) && strings.HasPrefix(p, filepath.Join(stateDir, backupsDir)+string(os.PathSeparator))
}

func hashOf(b []byte) string {
	sum := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// hashFile returns the hash of the file at path, of a link's target for a symlink, or ""
// when nothing is there.
func hashFile(path string) (string, error) {
	cur, err := readCurrent(path)
	if err != nil {
		return "", err
	}
	if cur.dir {
		return "", readErr(path, syscall.EISDIR)
	}
	return cur.hash(), nil
}

// decodeStrict decodes exactly one JSON value with no unknown fields and nothing after it.
func decodeStrict(b []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return errors.New("data after the JSON value")
	}
	return nil
}

// validHash accepts "" (no file) or "sha256:" and 64 lowercase hex digits.
func validHash(h string) bool {
	if h == "" {
		return true
	}
	hexPart, ok := strings.CutPrefix(h, "sha256:")
	if !ok || len(hexPart) != sha256.Size*2 {
		return false
	}
	_, err := hex.DecodeString(hexPart)
	return err == nil && strings.ToLower(hexPart) == hexPart
}

func invalid(path string) error {
	return msg.New("state.invalid", map[string]string{"file": path})
}
