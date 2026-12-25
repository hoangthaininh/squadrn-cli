// Command compatbump raises the max_version of one agent in internal/compat/agents.toml to a
// newer release that passed scripts/compat-check.sh, for agent-compat.yml. The ceiling of a 0.x
// agent moves with it, so it stays as far ahead as ADR 0032 allows (ADR 0068). It prints the old
// version, or nothing when the release is not newer, and refuses a pre-release or a release
// at the ceiling or past it: those need a person (ADR 0051). The maintainer's tool; it is not
// part of the squadrn binary.
package main

import (
	"flag"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/hoangthaininh/squadrn-cli/internal/compat"
)

const (
	agentsTOML = "internal/compat/agents.toml"
	changelog  = "CHANGELOG.md"
)

var names = map[string]string{"claude": "Claude Code", "codex": "Codex"}

func main() {
	agent := flag.String("agent", "", "claude or codex")
	version := flag.String("version", "", "the release that passed the checks, such as 2.1.350")
	flag.Parse()
	data, err := os.ReadFile(agentsTOML)
	if err == nil {
		var out []byte
		var old, ceiling string
		out, old, ceiling, err = bump(data, *agent, *version)
		if err == nil && old != "" {
			err = os.WriteFile(agentsTOML, out, 0o644) //nolint:gosec // a tracked file
		}
		if err == nil && old != "" {
			err = noteChangelog(*agent, *version, ceiling)
		}
		if err == nil && old != "" {
			fmt.Println(old)
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "compatbump:", err)
		os.Exit(1)
	}
}

// bump returns data with the max_version of agent's table set to version, the version it
// replaces, and the new ceiling when that moved too, which it does for a 0.x agent only: from
// 1.0 on, a new minor is for a person to look at. old is "" and data unchanged when version
// is not newer.
func bump(data []byte, agent, version string) (out []byte, old, ceiling string, err error) {
	a, ok := compat.For(agent)
	if !ok {
		return nil, "", "", fmt.Errorf("unknown agent %q", agent)
	}
	v, ok := compat.ParseVersion(version)
	if !ok {
		return nil, "", "", fmt.Errorf("%q is not a release such as 2.1.350; pre-releases are left to a person", version)
	}
	hi, _ := compat.ParseVersion(a.MaxVersion)
	top, _ := compat.ParseVersion(a.Ceiling)
	if v.Compare(hi) <= 0 {
		return data, "", "", nil
	}
	if v.Compare(top) >= 0 {
		return nil, "", "", fmt.Errorf("%s %s is at the ceiling %s or past it; raising the ceiling is a person's call", agent, version, a.Ceiling)
	}
	text := string(data)
	start := strings.Index(text, "\n["+agent+"]\n")
	if start < 0 {
		return nil, "", "", fmt.Errorf("%s has no [%s] table", agentsTOML, agent)
	}
	end := len(text)
	if next := regexp.MustCompile(`\n\[[a-z]+\]\n`).FindStringIndex(text[start+1:]); next != nil {
		end = start + 1 + next[0]
	}
	table := text[start:end]
	if table, old, err = set(table, "max_version", version); err != nil {
		return nil, "", "", err
	}
	if next := v.HighestCeiling(); v.Major == 0 && next.Compare(top) > 0 {
		ceiling = next.String()
		if table, _, err = set(table, "ceiling", ceiling); err != nil {
			return nil, "", "", err
		}
	}
	return []byte(text[:start] + table + text[end:]), old, ceiling, nil
}

// set gives key in table a new value and returns the one it replaces.
func set(table, key, value string) (out, old string, err error) {
	m := regexp.MustCompile(`(?m)^` + key + ` = "([^"]*)"$`).FindStringSubmatchIndex(table)
	if m == nil {
		return "", "", fmt.Errorf("%s has a table without a %s line", agentsTOML, key)
	}
	return table[:m[2]] + value + table[m[3]:], table[m[2]:m[3]], nil
}

// noteChangelog says under [Unreleased] that this release now tests agent at version and, when
// ceiling is set, accepts it below that, in a Compatibility section, which raises only the
// patch version (tools/releasenotes). An earlier entry for the same agent is replaced.
func noteChangelog(agent, version, ceiling string) error {
	data, err := os.ReadFile(changelog)
	if err != nil {
		return err
	}
	out, err := note(string(data), "Tested with "+names[agent], version)
	if err == nil && ceiling != "" {
		out, err = note(out, "Accepts "+names[agent]+" below", ceiling)
	}
	if err != nil {
		return err
	}
	return os.WriteFile(changelog, []byte(out), 0o644) //nolint:gosec // a tracked file
}

func note(text, says, version string) (string, error) {
	line := "- " + says + " " + version + "."
	head := regexp.MustCompile(`(?m)^## \[Unreleased\][ \t]*\n`).FindStringIndex(text)
	if head == nil {
		return "", fmt.Errorf("%s has no ## [Unreleased] heading", changelog)
	}
	end := len(text)
	if next := regexp.MustCompile(`(?m)^## \[`).FindStringIndex(text[head[1]:]); next != nil {
		end = head[1] + next[0]
	}
	section := text[head[1]:end]
	earlier := regexp.MustCompile(`(?m)^- ` + regexp.QuoteMeta(says) + ` [^\n]*(\n  [^\n]*)*$`)
	switch {
	case earlier.MatchString(section):
		section = earlier.ReplaceAllLiteralString(section, line)
	case strings.Contains(section, "### Compatibility\n"):
		section = strings.Replace(section, "### Compatibility\n\n", "### Compatibility\n\n"+line+"\n", 1)
	default:
		section = strings.TrimRight(section, "\n") + "\n\n### Compatibility\n\n" + line + "\n\n"
		section = strings.TrimLeft(section, "\n")
		section = "\n" + section
	}
	return text[:head[1]] + section + text[end:], nil
}
