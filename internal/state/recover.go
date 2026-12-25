package state

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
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
	for _, k := range s.Keys {
		if k.Name == "" || !validHash(k.After) {
			return false
		}
	}
	switch {
	case s.Action == ActionDelete:
		return s.After == "" && len(s.Content) == 0 && s.Mode == 0 && s.Link == ""
	case s.Action != ActionCreate && s.Action != ActionModify:
		return false
	case s.Link != "":
		return s.After == linkHash(s.Link) && len(s.Content) == 0 && s.Mode == 0 && len(s.Keys) == 0
	}
	return s.After == hashOf(s.Content) && s.Mode != 0 && s.Mode&^fs.ModePerm == 0
}

func (m *Manifest) recoverStep(s step, report *RecoveryReport) error {
	if fi, err := os.Lstat(s.Path); err == nil && !fi.Mode().IsRegular() && fi.Mode()&fs.ModeSymlink == 0 {
		// A directory now sits where squadrn wrote a file: not squadrn's to touch.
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
		if fi, err := os.Lstat(s.Path); err == nil && s.Link == "" && fi.Mode().Perm() != s.Mode.Perm() {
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
		if len(s.Keys) > 0 {
			m.recordLandedKeys(s)
			return nil
		}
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

// recordLandedKeys records the keys of an interrupted change that the file, edited
// since by someone else, holds as squadrn wrote them: the agent may rewrite the file after
// the crash, and a key squadrn wrote must stay known so uninstall can take it out.
func (m *Manifest) recordLandedKeys(s step) {
	cur, err := readCurrent(s.Path)
	if err != nil || cur.link || cur.dir {
		return
	}
	doc, err := openDoc(s.Path, cur.data)
	if err != nil {
		return
	}
	for _, k := range s.Keys {
		st := doc.state(k.Name)
		if k.After != "" && st.present && st.hash == k.After || k.After == "" && st.owned && !st.present {
			m.recordKey(s.Path, k)
		}
	}
}

// Sweep deletes what a killed process left in dirs: the temporary files of WriteAtomic and
// Link, and the folders the shim and sync unpack the core plugin into, named .sqd-unpack-.
// Only entries older than age go, since a shim, which takes no lock, may be unpacking now.
func Sweep(age time.Duration, dirs ...string) {
	cutoff := time.Now().Add(-age)
	for _, dir := range dirs {
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			name := e.Name()
			if !strings.HasPrefix(name, tempPrefix) && !strings.HasPrefix(name, unpackPrefix) {
				continue
			}
			if fi, err := e.Info(); err != nil || fi.ModTime().After(cutoff) {
				continue
			}
			_ = os.RemoveAll(filepath.Join(dir, name))
		}
	}
}

// unpackPrefix names the temporary folders of the core plugin, as the shim and sync make them.
const unpackPrefix = ".sqd-unpack-"

// removeTemps deletes temporary files WriteAtomic left in dir when its process was killed.
func removeTemps(dir string) {
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), tempPrefix) && (e.Type().IsRegular() || e.Type()&fs.ModeSymlink != 0) {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

// Pending counts the changes a journal left by an interrupted run still holds, without
// finishing them or taking the lock, for sqd doctor. A journal that Recover would refuse is
// state.invalid.
func Pending(stateDir string) (int, error) {
	path := filepath.Join(stateDir, journalFile)
	b, err := os.ReadFile(path) //nolint:gosec // the journal lives in squadrn's own state directory
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, readErr(path, err)
	}
	var j journal
	if err := decodeStrict(b, &j); err != nil || j.Schema != stateSchema {
		return 0, invalid(path)
	}
	for _, s := range j.Steps {
		if !validStep(stateDir, s) {
			return 0, invalid(path)
		}
	}
	return len(j.Steps), nil
}
