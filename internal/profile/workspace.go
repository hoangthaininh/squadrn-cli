package profile

import (
	"path/filepath"

	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// WorkspaceFor returns the workspace that owns dir: the one whose directory is the longest
// prefix of dir, compared by whole directory names after resolving symlinks, and without
// case on macOS (INV-2). The answer does not depend on the order of the tables.
func (p *Profile) WorkspaceFor(dir string) (Workspace, bool) {
	target := canonicalDir(dir)
	if !filepath.IsAbs(target) {
		if abs, err := filepath.Abs(target); err == nil {
			target = abs
		}
	}
	var best Workspace
	found := false
	for name, ws := range p.Workspaces {
		root := ws.canonicalDir
		if root == "" {
			// A Profile not built by Load has no precomputed directory.
			root = canonicalDir(ws.Dir)
		}
		if !xdg.Contains(root, target) {
			continue
		}
		bestRoot := best.canonicalDir
		switch {
		case !found, len(root) > len(bestRoot), len(root) == len(bestRoot) && name < best.Name:
			best, found = ws, true
			best.Name, best.canonicalDir = name, root
		}
	}
	return best, found
}
