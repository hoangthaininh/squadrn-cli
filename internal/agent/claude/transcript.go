package claude

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// maxProjectName is the longest project folder name Claude Code writes as it is; a longer
// one is cut and followed by a hash of the whole path, which the docs do not specify
// (Claude Code docs, Sessions, "Where transcripts are stored").
const maxProjectName = 200

// ProjectDirName is the folder under projects/ where Claude Code keeps the transcripts of
// sessions started in dir: the path with every character other than an ASCII letter or digit
// replaced by "-". Claude Code counts characters as JavaScript does, in UTF-16 code units, so
// a character outside the Basic Multilingual Plane becomes two. false when the name is too
// long to derive.
func ProjectDirName(dir string) (string, bool) {
	var b strings.Builder
	for _, r := range dir {
		switch {
		case 'a' <= r && r <= 'z', 'A' <= r && r <= 'Z', '0' <= r && r <= '9':
			b.WriteRune(r)
		case r > 0xFFFF:
			b.WriteString("--")
		default:
			b.WriteByte('-')
		}
	}
	if b.Len() > maxProjectName {
		return "", false
	}
	return b.String(), true
}

// NewestTranscript returns the absolute path of the transcript last written among the
// sessions started in dir under the account folder configDir, and false when there is none.
// projectName, when set, is the folder Claude Code was told to use instead of the derived
// one (CLAUDE_CODE_PROJECT_DIR_NAME). Only names and modification times are read, never a
// transcript's content.
func NewestTranscript(configDir, dir, projectName string) (string, bool, error) {
	if projectName == "" || strings.ContainsAny(projectName, `/\`) || projectName == "." || projectName == ".." {
		var ok bool
		if projectName, ok = ProjectDirName(dir); !ok {
			return "", false, nil
		}
	}
	folder := filepath.Join(configDir, "projects", projectName)
	entries, err := os.ReadDir(folder)
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	var newest string
	var newestTime time.Time
	for _, e := range entries {
		if !e.Type().IsRegular() || filepath.Ext(e.Name()) != ".jsonl" {
			continue
		}
		fi, err := e.Info()
		if err != nil {
			continue // removed since the listing
		}
		t := fi.ModTime()
		if newest == "" || t.After(newestTime) || (t.Equal(newestTime) && e.Name() > filepath.Base(newest)) {
			newest, newestTime = filepath.Join(folder, e.Name()), t
		}
	}
	return newest, newest != "", nil
}
