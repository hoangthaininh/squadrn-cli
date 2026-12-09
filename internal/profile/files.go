package profile

import (
	"errors"
	"path"
	"strings"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

// TreeEntry is one path of a profile commit, as git ls-tree lists it: mode and path.
type TreeEntry struct{ Mode, Path string }

// File modes git records.
const (
	modeFile = "100644"
	modeExec = "100755"
	modeLink = "120000"
)

// CheckFiles returns a problem for every path a profile must not hold (ADR-0007): a profile
// is data, so it holds only squadrn.toml, policies/*.md, AGENTS.md and README.md, each a
// plain file, never executable, never a link or a submodule.
func CheckFiles(files []TreeEntry) []Problem {
	var problems []Problem
	for _, f := range files {
		switch {
		case !dataFile(f.Path):
			problems = append(problems, Problem{Path: f.Path, Message: msg.Text("profile.problem.not_data", nil)})
		case f.Mode == modeExec:
			problems = append(problems, Problem{Path: f.Path, Message: msg.Text("profile.problem.executable", nil)})
		case f.Mode == modeLink:
			problems = append(problems, Problem{Path: f.Path, Message: msg.Text("profile.problem.link", nil)})
		case f.Mode != modeFile:
			problems = append(problems, Problem{Path: f.Path, Message: msg.Text("profile.problem.not_data", nil)})
		}
	}
	return problems
}

func dataFile(p string) bool {
	switch p {
	case "squadrn.toml", "AGENTS.md", "README.md":
		return true
	}
	dir, name := path.Split(p)
	return dir == "policies/" && strings.HasSuffix(name, ".md") && len(name) > len(".md")
}

// Parse validates a profile held in memory, such as squadrn.toml at a commit not yet
// checked out, with the files of that commit: one ValidationError lists every problem,
// sorted by path. With files, a workspace's policy must be one of them; without, as for a
// repository with no commit yet, only its form is checked.
func Parse(data []byte, home string, files []TreeEntry) (*Profile, error) {
	var paths map[string]bool
	if len(files) > 0 {
		paths = make(map[string]bool, len(files))
		for _, f := range files {
			paths[f.Path] = true
		}
	}
	p, err := parse(data, home, paths)
	extra := CheckFiles(files)
	if len(extra) == 0 {
		return p, err
	}
	var invalid *ValidationError
	switch {
	case errors.As(err, &invalid):
		invalid.Problems = append(extra, invalid.Problems...)
		sortProblems(invalid.Problems)
		return nil, invalid
	case err != nil:
		return nil, err
	}
	sortProblems(extra)
	return nil, &ValidationError{Problems: extra}
}
