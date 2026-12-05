package state

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// RecoveryReport says what Recover did with a journal left by an interrupted run.
type RecoveryReport struct {
	Finished  int      // changes now in their target state and recorded in the manifest
	Conflicts []string // paths changed by someone else since; left as they are
}

// Recover finishes a journal left by an interrupted Apply (INV-7). For each change, a file
// already at its target hash is recorded in the manifest; one still at its before hash is
// applied now; any other content means the user edited it, so it is kept and reported. A
// change that cannot be read or written is left as it is and its error returned, after the
// others are finished, the manifest saved and the journal removed: one bad file never blocks
// every later command. Every write command calls it, under the lock, before anything else.
func Recover(stateDir string, m *Manifest) (RecoveryReport, error) {
	var report RecoveryReport
	// A crash while the journal itself was written leaves its temp file here, holding the
	// whole planned content; the caller holds the lock, so no other writer owns it.
	removeTemps(stateDir)
	path := filepath.Join(stateDir, journalFile)
	b, err := os.ReadFile(path) //nolint:gosec // the journal lives in squadrn's own state directory
	if errors.Is(err, fs.ErrNotExist) {
		return report, nil
	}
	if err != nil {
		return report, readErr(path, err)
	}
	var j journal
	if err := decodeStrict(b, &j); err != nil || j.Schema != stateSchema {
		return report, invalid(path)
	}
	for _, s := range j.Steps {
		if !validStep(stateDir, s) {
			return report, invalid(path)
		}
	}
	var errs []error
	for _, s := range j.Steps {
		if err := m.recoverStep(s, &report); err != nil {
			errs = append(errs, err) // each names its path
		}
		removeTemps(filepath.Dir(s.Path))
		if s.Backup != "" {
			removeTemps(filepath.Dir(s.Backup))
		}
	}
	if err := m.Save(); err != nil {
		return report, errors.Join(append(errs, err)...)
	}
	if err := removeJournal(stateDir); err != nil {
		errs = append(errs, err)
	}
	return report, errors.Join(errs...)
}

// validStep checks a journal step the way Apply writes it, so a damaged or edited journal
// cannot make Recover write content other than the hash it records, or strip a file's mode.
func validStep(stateDir string, s step) bool {
	if !cleanAbs(s.Path) || !validHash(s.Before) || !validHash(s.After) ||
		s.Backup != "" && (s.Before == "" || !underBackups(stateDir, s.Backup)) {
		return false
	}
	switch s.Action {
	case ActionDelete:
		return s.After == "" && len(s.Content) == 0 && s.Mode == 0
	case ActionCreate, ActionModify:
		return s.After == hashOf(s.Content) && s.Mode != 0 && s.Mode&^fs.ModePerm == 0
	}
	return false
}

func (m *Manifest) recoverStep(s step, report *RecoveryReport) error {
	if fi, err := os.Lstat(s.Path); err == nil && !fi.Mode().IsRegular() {
		// A link or directory now sits where squadrn wrote a file: not squadrn's to touch.
		report.Conflicts = append(report.Conflicts, s.Path)
		return nil
	}
	current, err := hashFile(s.Path)
	if err != nil {
		// The file exists but cannot be read, so its write may have landed: keep tracking it
		// rather than forget a file squadrn may have changed.
		if s.Action != ActionDelete {
			m.record(s)
		}
		return err
	}
	switch current {
	case s.After:
		// A mode-only change has the same content before and after: take its backup and
		// apply the mode if the crash came first.
		if s.Before == s.After && s.Backup != "" {
			if err := s.backup(false); err != nil {
				return err
			}
		}
		if fi, err := os.Lstat(s.Path); err == nil && fi.Mode().Perm() != s.Mode.Perm() {
			if err := s.write(); err != nil {
				return err
			}
		}
	case s.Before:
		if s.Backup != "" {
			if err := s.backup(false); err != nil {
				return err
			}
		}
		if err := s.write(); err != nil {
			return err
		}
	default:
		report.Conflicts = append(report.Conflicts, s.Path)
		// The original was backed up before the user's edit: keep it in the manifest, so
		// uninstall can still restore it. A differing After marks the edit as the user's.
		if _, err := os.Lstat(s.Backup); s.Backup != "" && err == nil {
			m.record(s)
		}
		return nil
	}
	m.record(s)
	report.Finished++
	return nil
}

// removeTemps deletes temporary files WriteAtomic left in dir when its process was killed.
func removeTemps(dir string) {
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), tempPrefix) && e.Type().IsRegular() {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}
