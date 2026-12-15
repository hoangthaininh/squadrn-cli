// Command compatbump raises the max_version of one agent in internal/compat/agents.toml to a
// newer release that passed scripts/compat-check.sh, for agent-compat.yml. It prints the old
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
		var old string
		out, old, err = bump(data, *agent, *version)
		if err == nil && old != "" {
			err = os.WriteFile(agentsTOML, out, 0o644) //nolint:gosec // a tracked file
		}
		if err == nil && old != "" {
			err = noteChangelog(*agent, *version)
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

var maxLine = regexp.MustCompile(`(?m)^max_version = "([^"]*)"$`)

// bump returns data with the max_version of agent's table set to version, and the version it
// replaces; old is "" and data unchanged when version is not newer.
func bump(data []byte, agent, version string) (out []byte, old string, err error) {
	a, ok := compat.For(agent)
	if !ok {
		return nil, "", fmt.Errorf("unknown agent %q", agent)
	}
	v, ok := compat.ParseVersion(version)
	if !ok {
		return nil, "", fmt.Errorf("%q is not a release such as 2.1.350; pre-releases are left to a person", version)
	}
	hi, _ := compat.ParseVersion(a.MaxVersion)
	ceiling, _ := compat.ParseVersion(a.Ceiling)
	if v.Compare(hi) <= 0 {
		return data, "", nil
	}
	if v.Compare(ceiling) >= 0 {
		return nil, "", fmt.Errorf("%s %s is at the ceiling %s or past it; raising the ceiling is a person's call", agent, version, a.Ceiling)
	}
	text := string(data)
	start := strings.Index(text, "\n["+agent+"]\n")
	if start < 0 {
		return nil, "", fmt.Errorf("%s has no [%s] table", agentsTOML, agent)
	}
	end := len(text)
	if next := regexp.MustCompile(`\n\[[a-z]+\]\n`).FindStringIndex(text[start+1:]); next != nil {
		end = start + 1 + next[0]
	}
	table := text[start:end]
	m := maxLine.FindStringSubmatchIndex(table)
	if m == nil {
		return nil, "", fmt.Errorf("the [%s] table has no max_version line", agent)
	}
	old = table[m[2]:m[3]]
	table = table[:m[2]] + version + table[m[3]:]
	return []byte(text[:start] + table + text[end:]), old, nil
}

// noteChangelog says under [Unreleased] that this release now tests agent at version, in a
// Compatibility section, which raises only the patch version (tools/releasenotes). An
// earlier line for the same agent is replaced.
func noteChangelog(agent, version string) error {
	data, err := os.ReadFile(changelog)
	if err != nil {
		return err
	}
	out, err := note(string(data), names[agent], version)
	if err != nil {
		return err
	}
	return os.WriteFile(changelog, []byte(out), 0o644) //nolint:gosec // a tracked file
}

func note(text, name, version string) (string, error) {
	line := "- Tested with " + name + " " + version + "."
	head := regexp.MustCompile(`(?m)^## \[Unreleased\][ \t]*\n`).FindStringIndex(text)
	if head == nil {
		return "", fmt.Errorf("%s has no ## [Unreleased] heading", changelog)
	}
	end := len(text)
	if next := regexp.MustCompile(`(?m)^## \[`).FindStringIndex(text[head[1]:]); next != nil {
		end = head[1] + next[0]
	}
	section := text[head[1]:end]
	earlier := regexp.MustCompile(`(?m)^- Tested with ` + regexp.QuoteMeta(name) + ` [^\n]*$`)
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
