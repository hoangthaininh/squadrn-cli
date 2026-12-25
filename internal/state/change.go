// Package state writes files safely: atomic writes, the manifest of managed files, the
// process lock, and the intent journal that makes Apply crash-safe (INV-7).
package state

import (
	"io/fs"
	"slices"
	"strings"
	"time"
)

// Action is what a Change does to its path.
type Action string

// Actions a Change can take.
const (
	ActionCreate Action = "create"
	ActionModify Action = "modify"
	ActionDelete Action = "delete"
)

// Change is one planned write.
type Change struct {
	Action  Action
	Path    string // absolute
	Content []byte // new content; empty for delete
	Mode    fs.FileMode
	// JSONKey asks for one key of the JSON or TOML file at Path, Content holding its value as
	// JSON; only Reconcile reads it, and folds every key of a file into one change of the
	// whole file.
	JSONKey string
	// Seed, on JSONKey changes, is what the file holds when squadrn creates it: every key
	// asked for, laid out for people to read.
	Seed    []byte
	Symlink string // non-empty: Path is a symlink to this target
	// Keys are the keys of the file at Path this change sets or removes. The manifest
	// records each of them instead of the whole file, which the user and the agent edit too.
	Keys []Key
	// Preserve, on a JSONKey change, marks a key squadrn only offers: written when the file
	// lacks it, and a value the user set or changed is left alone without a notice, such as
	// their own statusLine.
	Preserve bool
	// Yield, on a symlink, leaves what is at Path when squadrn did not put it there, with a
	// notice, instead of replacing it with a backup.
	Yield bool
	// Do applies a change to a path squadrn alone owns, outside the manifest and the
	// journal, such as the core plugin folder or a shim link. It must be atomic on its own,
	// so a crash leaves the old state or the new one, and the next plan repeats it.
	Do func() error
	// Planned marks a change Reconcile made from the disk; Before is the hash of what the
	// path held then ("" for nothing). Apply refuses it with state.file_changed if the path
	// changed since, such as a save while the user was reading the plan.
	Planned   bool
	Before    string
	Account   string // for display only
	Workspace string // for display only: the change belongs to this workspace's files
}

// Key is one managed key of a file, as the manifest records it.
type Key struct {
	Name  string `json:"name"`
	After string `json:"after,omitempty"` // hash of the value written; empty: removed
}

// KeyLabel lists the keys a change touches, without list elements, for display.
func (c Change) KeyLabel() string {
	var labels []string
	for _, k := range c.Keys {
		if l := keyLabel(k.Name); !slices.Contains(labels, l) {
			labels = append(labels, l)
		}
	}
	return strings.Join(labels, ", ")
}

// Plan is the ordered list of changes a write command makes.
type Plan []Change

// ApplyOptions control Apply.
type ApplyOptions struct {
	Stamp time.Time       // names the backup directory
	Done  <-chan struct{} // closed: stop at the next step boundary (Ctrl+C)
}

const (
	manifestFile = "manifest.json"
	journalFile  = "journal.json"
	lockFile     = "lock"
	backupsDir   = "backups"

	stateSchema = 1
	dirMode     = 0o700
	privateMode = 0o600
)
