// Package state writes files safely: atomic writes, the manifest of managed files, the
// process lock, and the intent journal that makes Apply crash-safe (INV-7).
package state

import (
	"io/fs"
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
	JSONKey string // non-empty: change only this key of the JSON file at Path
	Symlink string // non-empty: Path is a symlink to this target
	Account string // for display only
}

// Plan is the ordered list of changes a write command makes.
type Plan []Change

// ApplyOptions control Apply.
type ApplyOptions struct {
	DryRun bool
	Stamp  time.Time // names the backup directory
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
