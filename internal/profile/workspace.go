package profile

import (
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// WorkspaceFor returns the workspace that owns dir: the one whose directory is the longest
// prefix of dir, compared on canonical paths at directory boundaries (INV-2). The result
// does not depend on the order of the tables in the profile.
func (p *Profile) WorkspaceFor(dir string) (Workspace, bool) {
	canonical, err := xdg.Canonical(dir)
	if err != nil {
		return Workspace{}, false
	}
	best, bestLen := "", -1
	for name, w := range p.Workspaces {
		root, ok := p.canonical[name]
		if !ok && w.Dir != "" {
			root = canonicalDir(w.Dir) // a Profile not built by Load
		}
		if root == "" || !xdg.Contains(root, canonical) {
			continue
		}
		// Equal lengths cannot both contain dir unless the roots are the same directory,
		// which validation rejects; the name breaks the tie anyway, for determinism.
		if len(root) > bestLen || len(root) == bestLen && name < best {
			best, bestLen = name, len(root)
		}
	}
	if bestLen < 0 {
		return Workspace{}, false
	}
	return p.Workspaces[best], true
}
