package cli

import (
	"context"
	"fmt"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
)

// sayGrants names what next lets agents do beyond old, after the changes the user is about to
// approve (ADR 0089), and returns it for --json. Without an old profile everything is new.
func (a *app) sayGrants(old, next *profile.Profile) []map[string]any {
	grants := profile.Grants(old, next)
	out := make([]map[string]any, 0, len(grants))
	if len(grants) == 0 {
		return out
	}
	p := a.printer()
	p.Line(msg.Text("profile.grants", nil))
	width := 0
	for _, g := range grants {
		width = max(width, len(g.Workspace))
	}
	for _, g := range grants {
		p.Line(fmt.Sprintf("  %-*s  %s", width, g.Workspace, g.Text()))
		entry := map[string]any{"workspace": g.Workspace, "kind": g.Kind, "value": g.Value, "was": nullable(g.Was)}
		if g.Kind == "gate" {
			entry["sandboxed"] = g.Boxed
		}
		out = append(out, entry)
	}
	return out
}

// profileAt reads the profile at a commit of dir, nil when there is none that can be read.
func profileAt(ctx context.Context, dir, commit, home string) *profile.Profile {
	if commit == "" {
		return nil
	}
	data, err := gitOut(ctx, dir, "cat-file", "blob", commit+":squadrn.toml")
	if err != nil {
		return nil
	}
	p, err := profile.Parse([]byte(data), home, nil)
	if err != nil {
		return nil
	}
	return p
}
