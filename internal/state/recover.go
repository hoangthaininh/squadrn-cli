package state

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// RecoveryReport says what Recover did with a journal left by an interrupted run.
type RecoveryReport struct {
	Finished  int      // changes now in their target state and recorded in the manifest
	Conflicts []string // paths changed by someone else since; left as they are
}

// Recover finishes a journal left by an interrupted Apply (INV-7). For each change, a file
// already at its target hash is recorded in the manifest; one still at its before hash is
// applied now; any other content means the user edited it, so it is kept and reported.
// Every write command calls it, under the lock, before anything else.
func Recover(stateDir string, m *Manifest) (RecoveryReport, error) {
	var report RecoveryReport
	path := filepath.Join(stateDir, journalFile)
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return report, nil
	}
	if err != nil {
		return report, err
	}
	var j journal
	if err := decodeStrict(b, &j); err != nil || j.Schema != stateSchema {
		return report, invalid(path)
	}
	for _, s := range j.Steps {
		if !filepath.IsAbs(s.Path) || (s.Action != ActionCreate && s.Action != ActionModify && s.Action != ActionDelete) {
			return report, invalid(path)
		}
	}
	for _, s := range j.Steps {
		current, err := hashFile(s.Path)
		if err != nil {
			return report, err
		}
		switch current {
		case s.After:
		case s.Before:
			if s.Backup != "" {
				if err := s.backup(false); err != nil {
					return report, err
				}
			}
			if err := s.write(); err != nil {
				return report, err
			}
		default:
			report.Conflicts = append(report.Conflicts, s.Path)
			continue
		}
		m.record(s)
		report.Finished++
	}
	if err := m.Save(); err != nil {
		return report, err
	}
	return report, removeJournal(stateDir)
}
