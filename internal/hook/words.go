package hook

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"mvdan.cc/sh/v3/syntax"
)

// Markers stand in a word's value for what only matters unquoted: a glob star, a leading
// tilde and $HOME. A quoted * or ~ stays a plain character, so rm '*' is not a wildcard.
const (
	markHome  = "\x00HOME"
	markStar  = "\x01"
	markTilde = "\x02"
)

// maxBraceWords bounds brace expansion: {a,b}{a,b}... doubles with every group.
const maxBraceWords = 64

// arg is one shell word as far as it can be known without running anything.
type arg struct {
	value string // quotes removed, escapes resolved, markers in place
	known bool   // false when part of the word comes from an expansion other than $HOME
	word  *syntax.Word
}

// text is the value with the markers written back as the shell spelled them.
func (a arg) text() string {
	if !strings.ContainsAny(a.value, markHome[:1]+markStar+markTilde) {
		return a.value
	}
	return strings.NewReplacer(markHome, "$HOME", markStar, "*", markTilde, "~").Replace(a.value)
}

// args turns words into args, expanding braces the way bash does before running a command.
func args(words []*syntax.Word) []arg {
	out := make([]arg, 0, len(words))
	for _, w := range words {
		for _, e := range braces(w) {
			out = append(out, wordArg(e))
		}
	}
	return out
}

// braces expands the brace groups of w into words, or returns w alone when it has none or
// would expand into more than maxBraceWords. Sequences such as {1..3} stay as written.
func braces(w *syntax.Word) []*syntax.Word {
	if !hasBraceLit(w) {
		return []*syntax.Word{w}
	}
	split := &syntax.Word{Parts: append([]syntax.WordPart(nil), w.Parts...)}
	if !syntax.SplitBraces(split) {
		return []*syntax.Word{w}
	}
	alts := [][]syntax.WordPart{nil}
	for _, part := range split.Parts {
		b, ok := part.(*syntax.BraceExp)
		if !ok || b.Sequence {
			for i := range alts {
				alts[i] = append(alts[i], part)
			}
			continue
		}
		var next [][]syntax.WordPart
		for _, prefix := range alts {
			for _, elem := range b.Elems {
				for _, e := range braces(elem) {
					next = append(next, append(append([]syntax.WordPart(nil), prefix...), e.Parts...))
				}
				if len(next) > maxBraceWords {
					return []*syntax.Word{w}
				}
			}
		}
		alts = next
	}
	words := make([]*syntax.Word, len(alts))
	for i, parts := range alts {
		words[i] = &syntax.Word{Parts: parts}
	}
	return words
}

func hasBraceLit(w *syntax.Word) bool {
	for _, part := range w.Parts {
		if lit, ok := part.(*syntax.Lit); ok && strings.Contains(lit.Value, "{") {
			return true
		}
	}
	return false
}

func wordArg(w *syntax.Word) arg {
	var b strings.Builder
	known := true
	for i, part := range w.Parts {
		if !partValue(&b, part, false, i == 0) {
			known = false
		}
	}
	return arg{value: b.String(), known: known, word: w}
}

// partValue writes the value of one part; it reports false when the value is not known.
func partValue(b *strings.Builder, part syntax.WordPart, quoted, first bool) bool {
	switch p := part.(type) {
	case *syntax.Lit:
		if quoted {
			b.WriteString(unescapeQuoted(p.Value))
		} else {
			unescapeBare(b, p.Value, first)
		}
		return true
	case *syntax.SglQuoted:
		if p.Dollar {
			b.WriteString(ansiC(p.Value))
		} else {
			b.WriteString(p.Value)
		}
		return true
	case *syntax.DblQuoted:
		known := true
		for _, q := range p.Parts {
			if !partValue(b, q, true, false) {
				known = false
			}
		}
		return known
	case *syntax.ParamExp:
		if isHome(p) {
			b.WriteString(markHome)
			return true
		}
	}
	b.WriteString("\x03") // an unknown expansion: matches no pattern
	return false
}

// isHome reports $HOME, ${HOME}, and the forms that expand to HOME whenever it is set, as it
// always is: ${HOME:?}, ${HOME?msg}, ${HOME:-x}, ${HOME-x}, ${HOME:=x}, ${HOME=x}.
func isHome(p *syntax.ParamExp) bool {
	return p.Param != nil && p.Param.Value == "HOME" && !p.Excl && !p.Length && !p.Width && !p.IsSet &&
		p.Index == nil && p.Slice == nil && p.Repl == nil && homeExp(p.Exp) && p.Names == 0 &&
		p.NestedParam == nil && len(p.Modifiers) == 0 && p.Flags == nil
}

func homeExp(e *syntax.Expansion) bool {
	if e == nil {
		return true
	}
	switch e.Op {
	case syntax.ErrorUnset, syntax.ErrorUnsetOrNull, syntax.DefaultUnset, syntax.DefaultUnsetOrNull,
		syntax.AssignUnset, syntax.AssignUnsetOrNull:
		return true
	}
	return false
}

// unescapeBare resolves backslashes outside quotes and marks a bare * and a leading ~.
func unescapeBare(b *strings.Builder, s string, first bool) {
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '\\' && i+1 < len(s):
			i++
			b.WriteByte(s[i])
		case c == '*':
			b.WriteString(markStar)
		case c == '~' && first && i == 0:
			b.WriteString(markTilde)
		default:
			b.WriteByte(c)
		}
	}
}

// unescapeQuoted resolves the backslashes that double quotes honor: before $ ` " \ only.
func unescapeQuoted(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) && strings.IndexByte("$`\"\\", s[i+1]) >= 0 {
			i++
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// ansiC decodes the escapes of a $'...' string.
func ansiC(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	simple := map[byte]string{
		'a': "\a", 'b': "\b", 'e': "\x1b", 'E': "\x1b", 'f': "\f", 'n': "\n", 'r': "\r",
		't': "\t", 'v': "\v", '\\': `\`, '\'': "'", '"': `"`, '?': "?",
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 == len(s) {
			b.WriteByte(s[i])
			continue
		}
		i++
		c := s[i]
		if r, ok := simple[c]; ok {
			b.WriteString(r)
			continue
		}
		var digits, base, size int
		switch c {
		case 'x':
			digits, base, size = 2, 16, 1
		case 'u':
			digits, base, size = 4, 16, 0
		case 'U':
			digits, base, size = 8, 16, 0
		case '0', '1', '2', '3', '4', '5', '6', '7':
			digits, base, size = 3, 8, 1
			i-- // the digit is part of the number
		default:
			b.WriteByte('\\')
			b.WriteByte(c)
			continue
		}
		j := i + 1
		for j < len(s) && j-i-1 < digits && isDigit(s[j], base) {
			j++
		}
		if j == i+1 {
			b.WriteByte('\\')
			b.WriteByte(c)
			continue
		}
		n, _ := strconv.ParseUint(s[i+1:j], base, 32)
		switch {
		case size == 1:
			b.WriteByte(byte(n & 0xff)) // bash masks \777 to a byte too
		case n <= utf8.MaxRune:
			b.WriteRune(rune(n))
		}
		i = j - 1
	}
	return b.String()
}

func isDigit(c byte, base int) bool {
	if base == 8 {
		return c >= '0' && c <= '7'
	}
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}
