// Package secret names secrets by reference and resolves them only when a child process
// needs the value. A value travels as a Value, which never formats its bytes, and leaves
// this package only through Reveal (INV-6).
package secret

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// Ref points at a secret in a backend: "pass:...", "keychain:...", "op://..." or "env:...".
// It is never the secret value itself.
type Ref string

// Backend names, as the profile's secret_backend spells them.
const (
	BackendPass        = "pass"
	BackendKeychain    = "keychain"
	BackendOnePassword = "onepassword"
	BackendEnv         = "env"
)

// scheme is one reference form: its prefix and the rule its location must follow.
type scheme struct {
	backend, prefix string
	valid           func(loc string) bool
}

var schemes = []scheme{
	{BackendPass, "pass:", validPassPath},
	{BackendKeychain, "keychain:", validKeychainItem},
	{BackendOnePassword, "op://", validOnePasswordPath},
	{BackendEnv, "env:", envName.MatchString},
}

// envName is a portable environment variable name.
var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// parse returns r's scheme and the location after its prefix.
func (r Ref) parse() (scheme, string, bool) {
	for _, s := range schemes {
		if loc, ok := strings.CutPrefix(string(r), s.prefix); ok {
			return s, loc, true
		}
	}
	return scheme{}, "", false
}

// Valid reports whether r is a reference its backend can read: a known prefix followed by
// a location in that backend's form.
//   - pass:<path>: a relative path in the password store, no empty, "." or ".." part, not
//     starting with "-", which pass would read as a flag.
//   - keychain:<service>/<account>: both parts non-empty; the account may hold "/".
//   - op://<vault>/<item>/[<section>/]<field>: three or four parts.
//   - env:<NAME>: a portable variable name.
//
// Parts may hold plain spaces, as keychain services and 1Password names often do, but not
// at their ends; each part reaches its program as one argument. No other whitespace and no
// control characters.
func (r Ref) Valid() bool {
	s, loc, ok := r.parse()
	return ok && loc != "" && !strings.ContainsFunc(loc, unicode.IsControl) && s.valid(loc)
}

// Backend returns the backend r names, or "" when r has no known prefix.
func (r Ref) Backend() string {
	s, _, _ := r.parse()
	return s.backend
}

// validName reports whether one part of a location is non-empty, holds no whitespace other
// than plain spaces, and does not start or end with one.
func validName(part string) bool {
	return part != "" && strings.TrimSpace(part) == part && !strings.ContainsFunc(part, func(c rune) bool {
		return unicode.IsSpace(c) && c != ' '
	})
}

func validPassPath(loc string) bool {
	if strings.HasPrefix(loc, "-") {
		return false
	}
	for part := range strings.SplitSeq(loc, "/") {
		if !validName(part) || part == "." || part == ".." {
			return false
		}
	}
	return true
}

func validKeychainItem(loc string) bool {
	service, account, ok := strings.Cut(loc, "/")
	return ok && validName(service) && validName(account)
}

func validOnePasswordPath(loc string) bool {
	parts := strings.Split(loc, "/")
	return len(parts) >= 3 && len(parts) <= 4 && !slices.ContainsFunc(parts, func(p string) bool { return !validName(p) })
}

// command is the program that reads a reference and its arguments. Arguments carry only the
// reference, never a value; the value comes back on the program's stdout.
type command struct {
	name      string
	args      []string
	firstLine bool // pass keeps the secret on the first line and notes after it
	// unattended keeps pass from asking for a passphrase and shortens the wait for its output.
	unattended bool
}

var errNoCommand = errors.New("the env backend runs no program")

// command returns the program that reads r. r must be valid.
func (r Ref) command() (command, error) {
	s, loc, _ := r.parse()
	switch s.backend {
	case BackendPass:
		return command{name: "pass", args: []string{"show", loc}, firstLine: true}, nil
	case BackendKeychain:
		service, account, _ := strings.Cut(loc, "/")
		return command{name: "security", args: []string{"find-generic-password", "-s", service, "-a", account, "-w"}}, nil
	case BackendOnePassword:
		return command{name: "op", args: []string{"read", string(r)}}, nil
	}
	return command{}, errNoCommand
}

// Prefix is the start of a reference to one backend.
type Prefix struct{ Backend, Prefix string }

// Prefixes lists the prefixes a reference starts with, in the order of the backends.
func Prefixes() []Prefix {
	out := make([]Prefix, len(schemes))
	for i, s := range schemes {
		out[i] = Prefix{s.backend, s.prefix}
	}
	return out
}
