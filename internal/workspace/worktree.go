package workspace

import (
	"bufio"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// maxGitFile bounds what is read from a .git or commondir file; both hold one path.
const maxGitFile = 4096

// MainRepo returns the root of the repository whose linked worktree holds dir, reading only
// files: the .git file at the worktree root names its git directory, whose commondir file
// names the repository's own .git directory. A submodule also has a .git file but no
// commondir, and a normal checkout has a .git directory; neither is a worktree. A worktree
// of a bare repository has no main checkout to resolve by. As git does, the git directory
// must sit in the repository's worktrees folder and name this worktree back, so a folder
// cannot claim a workspace with a .git file of its own making.
func MainRepo(dir string) (string, bool) {
	for d := filepath.Clean(dir); ; d = filepath.Dir(d) {
		fi, err := os.Lstat(filepath.Join(d, ".git"))
		if err == nil {
			if !fi.Mode().IsRegular() {
				return "", false
			}
			return repoOfWorktree(d)
		}
		if filepath.Dir(d) == d {
			return "", false
		}
	}
}

func repoOfWorktree(root string) (string, bool) {
	gitdir, ok := strings.CutPrefix(readLine(filepath.Join(root, ".git")), "gitdir: ")
	if !ok || gitdir == "" {
		return "", false
	}
	if !filepath.IsAbs(gitdir) {
		gitdir = filepath.Join(root, gitdir)
	}
	common := readLine(filepath.Join(gitdir, "commondir"))
	if common == "" {
		return "", false
	}
	if !filepath.IsAbs(common) {
		common = filepath.Join(gitdir, common)
	}
	common = filepath.Clean(common)
	if filepath.Base(common) != ".git" || filepath.Dir(filepath.Clean(gitdir)) != filepath.Join(common, "worktrees") {
		return "", false
	}
	back := readLine(filepath.Join(gitdir, "gitdir"))
	if back == "" {
		return "", false
	}
	if !filepath.IsAbs(back) {
		back = filepath.Join(gitdir, back)
	}
	if !sameFile(back, filepath.Join(root, ".git")) {
		return "", false
	}
	return filepath.Dir(common), true
}

func sameFile(a, b string) bool {
	ai, err := os.Stat(a)
	if err != nil {
		return false
	}
	bi, err := os.Stat(b)
	return err == nil && os.SameFile(ai, bi)
}

// readLine returns the first line of a small file, or "" when it cannot be read.
func readLine(path string) string {
	f, err := os.Open(path) //nolint:gosec // a file of git's own layout, read to find a path
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	line, _ := bufio.NewReader(io.LimitReader(f, maxGitFile)).ReadString('\n')
	return strings.TrimSpace(line)
}
