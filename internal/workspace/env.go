package workspace

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
)

// Apply returns environ, a list of "NAME=value" entries, with vars applied: a set variable
// replaces every entry of that name, an unset one removes them, and a List variable puts its
// value first in the existing path list without repeating it. Other entries keep their
// order; set variables follow them in the order of vars.
func Apply(environ []string, vars []agent.EnvVar) []string {
	current := map[string]string{}
	touched := map[string]bool{}
	for _, v := range vars {
		touched[v.Name] = true
	}
	out := make([]string, 0, len(environ)+len(vars))
	for _, kv := range environ {
		name, value, _ := strings.Cut(kv, "=")
		if touched[name] {
			current[name] = value
			continue
		}
		out = append(out, kv)
	}
	for _, v := range vars {
		if v.Value == nil {
			continue
		}
		value := *v.Value
		if v.List {
			value = prependList(value, current[v.Name], v.Stale)
		}
		out = append(out, v.Name+"="+value)
	}
	return out
}

// prependList puts first before the entries of list, dropping empty entries, copies and
// entries inside the folder stale, when it is set.
func prependList(first, list, stale string) string {
	entries := []string{first}
	for _, e := range strings.Split(list, ":") {
		if stale != "" && strings.HasPrefix(filepath.Clean(e), stale+string(filepath.Separator)) {
			continue
		}
		if e != "" && !slices.Contains(entries, e) {
			entries = append(entries, e)
		}
	}
	return strings.Join(entries, ":")
}
