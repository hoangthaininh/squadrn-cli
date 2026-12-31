package doctor

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// lookPath finds name on pathEnv as a shell would: the first regular executable file, in
// absolute entries only. It does not skip the shims: doctor wants to know who comes first.
func lookPath(name, pathEnv string) (string, bool) {
	for _, dir := range filepath.SplitList(pathEnv) {
		if !filepath.IsAbs(dir) {
			continue
		}
		path := filepath.Join(dir, name)
		if fi, err := os.Stat(path); err == nil && fi.Mode().IsRegular() && fi.Mode().Perm()&0o111 != 0 {
			return path, true
		}
	}
	return "", false
}

// sameFile reports whether a and b are the same file, following links.
func sameFile(a, b string) bool {
	ai, err := os.Stat(a)
	if err != nil {
		return false
	}
	bi, err := os.Stat(b)
	return err == nil && os.SameFile(ai, bi)
}

// samePath compares two directories after resolving links, falling back to the names.
func samePath(a, b string) bool {
	if filepath.Clean(a) == filepath.Clean(b) {
		return true
	}
	return sameFile(a, b)
}

// readAccountSettings reads an account's settings.json.
func readAccountSettings(accountDir string) (map[string]any, error) {
	return readSettings(filepath.Join(accountDir, "settings.json"))
}

func readSettings(path string) (map[string]any, error) {
	b, err := os.ReadFile(path) //nolint:gosec // squadrn's own account file
	if err != nil {
		return nil, err
	}
	var v map[string]any
	if err := json.Unmarshal(b, &v); err != nil {
		return nil, err
	}
	return v, nil
}

// wrapperArgs splits processWrapper the way sync writes it: a JSON array of arguments when
// the path needs quoting, else words separated by spaces (Corporate launcher).
func wrapperArgs(wrapper string) []string {
	if strings.HasPrefix(wrapper, "[") {
		var argv []string
		if json.Unmarshal([]byte(wrapper), &argv) == nil {
			return argv
		}
		return nil
	}
	return strings.Fields(wrapper)
}

// hookBinaries returns the squadrn path of each hook command in hooks.json, in file order,
// each once. sync writes every command as "[ -x <bin> ] || { ...; }; exec <bin> internal
// hook <name>", with <bin> quoted for the shell (spec "Mẫu hooks.json").
func hookBinaries(path string) ([]string, error) {
	b, err := os.ReadFile(path) //nolint:gosec // squadrn's own core plugin
	if err != nil {
		return nil, err
	}
	var f struct {
		Hooks map[string][]struct {
			Hooks []struct {
				Command string `json:"command"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, err
	}
	var out []string
	for _, event := range sortedKeys(f.Hooks) {
		for _, group := range f.Hooks[event] {
			for _, h := range group.Hooks {
				bin := commandBinary(h.Command)
				if !slices.Contains(out, bin) {
					out = append(out, bin)
				}
			}
		}
	}
	return out, nil
}

// commandBinary is the program a hook command runs, unquoted; "" when the command has
// another form. The template starts with [ -x <binary> ], then execs the same word; reading
// the first word keeps a path that holds "exec " whole.
func commandBinary(command string) string {
	for _, prefix := range []string{"[ -x ", "exec "} {
		if rest, ok := strings.CutPrefix(command, prefix); ok {
			return shellWord(rest)
		}
	}
	return ""
}

// shellWord reads the first word of s as sync's shellQuote writes it: single-quoted runs
// joined by \', or a bare word up to a space; "" when a quote is not closed.
func shellWord(s string) string {
	var b strings.Builder
	for s != "" && s[0] != ' ' {
		switch {
		case s[0] == '\'':
			end := strings.IndexByte(s[1:], '\'')
			if end < 0 {
				return ""
			}
			b.WriteString(s[1 : 1+end])
			s = s[end+2:]
		case strings.HasPrefix(s, `\'`):
			b.WriteByte('\'')
			s = s[2:]
		default:
			b.WriteByte(s[0])
			s = s[1:]
		}
	}
	return b.String()
}

func sortedKeys[V any](m map[string]V) []string {
	return slices.Sorted(maps.Keys(m))
}
