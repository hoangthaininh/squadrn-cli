// Command stablewatch says when the squadrn of the stable channel is about to refuse a new
// agent release, for agent-compat.yml. It compares the ceilings that release was built with to
// the newest agents and prints the text of an issue, or nothing while there is room (ADR 0069).
// The maintainer's tool; it is not part of the squadrn binary.
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/hoangthaininh/squadrn-cli/internal/compat"
)

// near is how many minor releases of an agent below 1.0 before the ceiling the warning starts:
// about ten days at the pace of Codex.
const near = 2

// release is a squadrn release and the first version of each agent it refuses.
type release struct {
	version  string
	ceilings map[string]compat.Version
}

var agents = []struct{ key, name string }{{"claude", "Claude Code"}, {"codex", "Codex"}}

func main() {
	stable := flag.String("stable", "", "version of the stable channel, such as 0.3.1")
	stableTOML := flag.String("stable-agents", "", "its internal/compat/agents.toml")
	latest := flag.String("latest", "", "version of the newest release")
	latestTOML := flag.String("latest-agents", "", "its internal/compat/agents.toml")
	newest := map[string]*string{
		"claude": flag.String("claude", "", "newest Claude Code release"),
		"codex":  flag.String("codex", "", "newest Codex release"),
	}
	flag.Parse()
	text, err := run(*stable, *stableTOML, *latest, *latestTOML, newest)
	if err != nil {
		fmt.Fprintln(os.Stderr, "stablewatch:", err)
		os.Exit(1)
	}
	fmt.Print(text)
}

func run(stable, stableTOML, latest, latestTOML string, newest map[string]*string) (string, error) {
	s, err := load(stable, stableTOML)
	if err != nil {
		return "", err
	}
	l, err := load(latest, latestTOML)
	if err != nil {
		return "", err
	}
	versions := map[string]compat.Version{}
	for key, text := range newest {
		v, ok := compat.ParseVersion(*text)
		if !ok {
			return "", fmt.Errorf("the newest %s, %q, is not a release such as 2.1.350", key, *text)
		}
		versions[key] = v
	}
	return report(s, l, versions), nil
}

func load(version, path string) (release, error) {
	r := release{version: version, ceilings: map[string]compat.Version{}}
	if _, ok := compat.ParseVersion(version); !ok {
		return r, fmt.Errorf("%q is not a squadrn release such as 0.7.1", version)
	}
	data, err := os.ReadFile(path) //nolint:gosec // a file the workflow names
	if err != nil {
		return r, err
	}
	var file struct{ Claude, Codex struct{ Ceiling string } }
	if err := toml.Unmarshal(data, &file); err != nil {
		return r, fmt.Errorf("%s: %w", path, err)
	}
	for key, text := range map[string]string{"claude": file.Claude.Ceiling, "codex": file.Codex.Ceiling} {
		v, ok := compat.ParseVersion(text)
		if !ok {
			return r, fmt.Errorf("%s has no ceiling for %s", path, key)
		}
		r.ceilings[key] = v
	}
	return r, nil
}

// short reports whether newest is at the ceiling or, below 1.0, within near minors of it. From
// 1.0 on the next minor is always the ceiling, so only reaching it counts.
func short(ceiling, newest compat.Version) bool {
	if newest.Compare(ceiling) >= 0 {
		return true
	}
	return ceiling.Major == 0 && ceiling.Minor-newest.Minor <= near
}

func report(stable, latest release, newest map[string]compat.Version) string {
	var out strings.Builder
	var reasons []string
	ready := latest.version != stable.version // the newest release has room for all of them
	for _, a := range agents {
		ceiling, v := stable.ceilings[a.key], newest[a.key]
		if !short(ceiling, v) {
			continue
		}
		state := "is close to it"
		if v.Compare(ceiling) >= 0 {
			state = "is there already"
		}
		fmt.Fprintf(&out, "- squadrn %s, the stable channel, refuses %s from %s on: `sqd sync` stops. The newest, %s, %s.\n",
			stable.version, a.name, ceiling, v, state)
		fmt.Fprintf(&out, "- squadrn %s, the newest release, refuses it from %s on.\n", latest.version, latest.ceilings[a.key])
		reasons = append(reasons, fmt.Sprintf("stable stops at %s %s", a.name, ceiling))
		ready = ready && !short(latest.ceilings[a.key], v)
	}
	if out.Len() == 0 {
		return ""
	}
	if !ready {
		out.WriteString("\nThe newest release has no room either. Merge the open compatibility pull request, or raise the ceiling " +
			"in `internal/compat/agents.toml` by hand (ADR 0032), then run `make release` and promote that release.\n")
		return out.String()
	}
	fmt.Fprintf(&out, "\nPromote the newest release (ADR 0062), unless it has a problem of its own:\n\n"+
		"```sh\ngh workflow run channel-stable.yml -f tag=v%s -f reason=\"%s\"\n```\n\n"+
		"Seven days after its release it is promoted without this.\n", latest.version, strings.Join(reasons, "; "))
	return out.String()
}
