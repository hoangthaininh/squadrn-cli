package agent

import (
	"regexp"
	"slices"
	"strings"
)

var commandName = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// ParseCommands takes the subcommand names of a Commands section. A description may wrap
// onto further lines, so a name is taken only from a line indented at the column of the
// first entry (ADR 0016); "plugin|plugins" gives both names.
func ParseCommands(help []byte) []string {
	names := []string{}
	inside := false
	column := -1
	for line := range strings.SplitSeq(string(help), "\n") {
		line = strings.TrimRight(line, "\r")
		trimmed := strings.TrimSpace(line)
		if !inside {
			inside = trimmed == "Commands:"
			continue
		}
		if trimmed == "" {
			if len(names) > 0 {
				break
			}
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " \t"))
		if indent == 0 {
			break
		}
		if column < 0 {
			column = indent
		}
		if indent != column {
			continue
		}
		for name := range strings.SplitSeq(strings.Fields(trimmed)[0], "|") {
			if commandName.MatchString(name) && !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
	}
	slices.Sort(names)
	return names
}
