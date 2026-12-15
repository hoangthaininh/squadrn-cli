package claude

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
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

// Transcript is one session file of a folder: where it is, when it was last written and how
// large it is. Nothing of its content is read.
type Transcript struct {
	Path    string
	ModTime time.Time
	Size    int64
}

// NewestTranscript returns the absolute path of the transcript last written among the
// sessions started in dir under the account folder configDir, and false when there is none.
// projectName, when set, is the folder Claude Code was told to use instead of the derived
// one (CLAUDE_CODE_PROJECT_DIR_NAME). Only names and modification times are read, never a
// transcript's content.
func NewestTranscript(configDir, dir, projectName string) (string, bool, error) {
	list, err := Transcripts(configDir, dir, projectName, 1)
	if err != nil || len(list) == 0 {
		return "", false, err
	}
	return list[0].Path, true, nil
}

// Transcripts returns the transcripts of the sessions started in dir under configDir, last
// written first, at most limit of them; ties go by name, so the order is stable. Only names,
// modification times and sizes are read.
func Transcripts(configDir, dir, projectName string, limit int) ([]Transcript, error) {
	if projectName == "" || strings.ContainsAny(projectName, `/\`) || projectName == "." || projectName == ".." {
		var ok bool
		if projectName, ok = ProjectDirName(dir); !ok {
			return nil, nil
		}
	}
	folder := filepath.Join(configDir, "projects", projectName)
	entries, err := os.ReadDir(folder)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Transcript
	for _, e := range entries {
		if !e.Type().IsRegular() || filepath.Ext(e.Name()) != ".jsonl" {
			continue
		}
		fi, err := e.Info()
		if err != nil {
			continue // removed since the listing
		}
		out = append(out, Transcript{Path: filepath.Join(folder, e.Name()), ModTime: fi.ModTime(), Size: fi.Size()})
	}
	slices.SortFunc(out, func(a, b Transcript) int {
		if c := b.ModTime.Compare(a.ModTime); c != 0 {
			return c
		}
		return strings.Compare(filepath.Base(b.Path), filepath.Base(a.Path))
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
