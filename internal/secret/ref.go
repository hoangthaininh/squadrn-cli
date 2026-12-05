// Package secret names secrets by reference; values are resolved only when a child process
// needs them.
package secret

import (
	"strings"
	"unicode"
)

// Ref points at a secret in a backend: "pass:...", "keychain:...", "op://..." or "env:...".
// It is never the secret value itself.
type Ref string

var prefixes = []string{"pass:", "keychain:", "op://", "env:"}

// Valid reports whether r is a backend prefix followed by a non-empty location without
// spaces or control characters.
func (r Ref) Valid() bool {
	for _, prefix := range prefixes {
		rest, ok := strings.CutPrefix(string(r), prefix)
		if !ok {
			continue
		}
		return rest != "" && strings.IndexFunc(rest, func(c rune) bool {
			return unicode.IsSpace(c) || unicode.IsControl(c)
		}) < 0
	}
	return false
}
