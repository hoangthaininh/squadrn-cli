// Package secret resolves references to secrets kept in password managers and the
// environment. Only the reference type exists so far; the backends come later.
package secret

import "strings"

// Ref names a secret without holding it: "pass:...", "keychain:...", "op://...", "env:...".
type Ref string

var schemes = []string{"pass:", "keychain:", "op://", "env:"}

// Valid reports whether r starts with a known scheme followed by a name.
func (r Ref) Valid() bool {
	for _, s := range schemes {
		if rest, ok := strings.CutPrefix(string(r), s); ok {
			return strings.TrimSpace(rest) != ""
		}
	}
	return false
}
