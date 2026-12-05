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
	seen := make(map[[2]string]bool, len(mf.Entries))
	for _, e := range mf.Entries {
		key := [2]string{e.Path, e.JSONKey}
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
		return strings.Compare(a.JSONKey, b.JSONKey)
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
	return slices.IndexFunc(m.Entries, func(e Entry) bool { return e.Path == path && e.JSONKey == "" })
}

func (m *Manifest) entry(path string) Entry {
	if i := m.index(path); i >= 0 {
		return m.Entries[i]
	}
	return Entry{}
}

// record folds one applied change into the manifest, keeping the original before-state.
func (m *Manifest) record(c step) {
	i := m.index(c.Path)
	switch {
	case i >= 0 && c.After == "" && m.Entries[i].Action == EntryCreated:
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

// hashFile returns the hash of the file at path, or "" when it does not exist.
func hashFile(path string) (string, error) {
	b, err := os.ReadFile(path) //nolint:gosec // path is a file named in squadrn's own plan or journal
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", readErr(path, err)
	}
	return hashOf(b), nil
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
