package msg

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// phrase is a string with an optional singular form, chosen when Args[count] is "1".
type phrase struct {
	count string
	one   string
	other string
}

func (ph phrase) forms() []string {
	if ph.one == "" {
		return []string{ph.other}
	}
	return []string{ph.one, ph.other}
}

func (ph phrase) format(args map[string]string) string {
	s := ph.other
	if ph.one != "" && args[ph.count] == "1" {
		s = ph.one
	}
	return fill(s, args)
}

// Text renders an ordinary message by key. An unknown key renders as the key itself, so a
// typo stays visible instead of printing nothing.
func Text(key string, args map[string]string) string {
	tx, ok := texts[key]
	if !ok {
		return key
	}
	out := make([]string, 0, len(tx.parts))
	for _, ph := range tx.parts {
		if tx.dropZero && args[ph.countArg()] == "0" {
			continue
		}
		out = append(out, ph.format(args))
	}
	return strings.Join(out, ", ")
}

var placeholderRe = regexp.MustCompile(`\{([a-z_]+)\}`)

// countArg names the argument that selects the form, or the single placeholder of the phrase.
func (ph phrase) countArg() string {
	if ph.count != "" {
		return ph.count
	}
	if m := placeholderRe.FindAllStringSubmatch(ph.other, -1); len(m) == 1 {
		return m[0][1]
	}
	return ""
}

// fill replaces each {name} with args[name], escaped. An empty value also drops the space
// after it, so "sqd {command} --help" with no command reads "sqd --help".
func fill(s string, args map[string]string) string {
	var b strings.Builder
	rest := s
	for {
		loc := placeholderRe.FindStringSubmatchIndex(rest)
		if loc == nil {
			b.WriteString(rest)
			return b.String()
		}
		b.WriteString(rest[:loc[0]])
		name := rest[loc[2]:loc[3]]
		v, ok := args[name]
		if !ok {
			b.WriteString(rest[loc[0]:loc[1]])
		} else {
			b.WriteString(Escape(v))
		}
		rest = rest[loc[1]:]
		if ok && v == "" && strings.HasPrefix(rest, " ") {
			rest = rest[1:]
		}
	}
}

// Escape makes a value safe to print on a terminal. Values come from users, profiles pulled
// from remotes and file systems, so control characters, invalid UTF-8 and the bidirectional
// controls that reorder text are written as visible escapes (\n, \x1b, \u202e) instead of
// being able to move the cursor, recolor the screen or forge another line of output.
func Escape(s string) string {
	if !needsEscape(s) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == utf8.RuneError && size == 1:
			fmt.Fprintf(&b, `\x%02x`, s[i])
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\x%02x`, r)
		case unsafeRune(r):
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			b.WriteString(s[i : i+size])
		}
		i += size
	}
	return b.String()
}

func needsEscape(s string) bool {
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 || r < 0x20 || r == 0x7f || unsafeRune(r) {
			return true
		}
		i += size
	}
	return false
}

// unsafeRune reports C1 controls, the Unicode bidirectional marks (LRM, RLM, ALM),
// embeddings, overrides and isolates, and the line and paragraph separators, which some
// terminals treat as a new line.
func unsafeRune(r rune) bool {
	switch r {
	case 0x061c, 0x200e, 0x200f, 0x2028, 0x2029:
		return true
	}
	return r >= 0x80 && r <= 0x9f || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069
}
