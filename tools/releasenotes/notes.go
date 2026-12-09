package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// dep is the part of a docs.toml entry the notes show; tools/docscheck owns the full format.
type dep struct {
	ID       string `toml:"id"`
	URL      string `toml:"url"`
	Section  string `toml:"section"`
	Verified string `toml:"verified"`
	Hash     string `toml:"hash"`
}

// parseDeps reads the [[dep]] entries of a docs.toml. Empty data, a release from before
// docscheck existed, has none.
func parseDeps(data []byte) (map[string]dep, error) {
	var f struct {
		Dep []dep `toml:"dep"`
	}
	if err := toml.Unmarshal(data, &f); err != nil {
		return nil, err
	}
	out := make(map[string]dep, len(f.Dep))
	for _, d := range f.Dep {
		out[d.ID] = d
	}
	return out, nil
}

// change is one tracked docs section added, removed or re-verified against new text.
type change struct {
	kind string // added, changed or removed
	dep  dep
}

// diffDeps lists what changed between two docs.toml files, sorted by id: a section whose
// page, heading or recorded hash moved counts as changed.
func diffDeps(old, now map[string]dep) []change {
	var out []change
	for id, d := range now {
		o, ok := old[id]
		switch {
		case !ok:
			out = append(out, change{"added", d})
		case o.URL != d.URL || o.Section != d.Section || o.Hash != d.Hash:
			out = append(out, change{"changed", d})
		}
	}
	for id, d := range old {
		if _, ok := now[id]; !ok {
			out = append(out, change{"removed", d})
		}
	}
	slices.SortFunc(out, func(a, b change) int { return strings.Compare(a.dep.ID, b.dep.ID) })
	return out
}

// agentRange is the tested range and the ceiling of one agent, by its product name.
type agentRange struct{ name, min, max, ceiling string }

// notes is the markdown GoReleaser puts above the commit list.
type notes struct {
	tag, prev string
	agents    []agentRange
	deps      int // sections tracked at this release
	changes   []change
}

func (n notes) render() string {
	var b strings.Builder
	if t, _ := parseTag(n.tag); t.prerelease() {
		v := strings.TrimPrefix(n.tag, "v")
		fmt.Fprintf(&b, "> **Pre-release for testing.** The install script and Homebrew install only stable\n")
		fmt.Fprintf(&b, "> releases; to try this one:\n>\n")
		fmt.Fprintf(&b, "> ```sh\n> curl -fsSL https://github.com/hoangthaininh/squadrn-cli/releases/download/%s/install.sh | SQUADRN_VERSION=%s sh\n> ```\n\n", n.tag, v)
	}
	b.WriteString("## Tested agent versions\n\n")
	for _, a := range n.agents {
		fmt.Fprintf(&b, "- %s %s to %s, accepted below %s\n", a.name, a.min, a.max, a.ceiling)
	}
	b.WriteString("\nA newer version below the ceiling works without a warning. With an older version, or at the\n" +
		"ceiling and past it, `sqd sync` stops until you pass `--force`, and `sqd doctor` warns.\n\n")
	b.WriteString("## Tracked docs\n\n")
	fmt.Fprintf(&b, "squadrn relies on %d sections of the Claude Code, Claude API and Codex docs, listed in\n", n.deps)
	b.WriteString("`tools/docscheck/docs.toml`. ")
	switch {
	case n.prev == "":
		b.WriteString("This is the first release.\n")
	case len(n.changes) == 0:
		fmt.Fprintf(&b, "None changed since %s.\n", n.prev)
	default:
		fmt.Fprintf(&b, "Changed since %s:\n\n", n.prev)
		for _, c := range n.changes {
			fmt.Fprintf(&b, "- %s `%s`: [%s](%s)", c.kind, c.dep.ID, c.dep.Section, c.dep.URL)
			if c.kind != "removed" && c.dep.Verified != "" {
				fmt.Fprintf(&b, ", verified %s", c.dep.Verified)
			}
			b.WriteString("\n")
		}
	}
	// GoReleaser puts a blank line between the header and "## Changelog" itself.
	return strings.TrimRight(b.String(), "\n")
}
