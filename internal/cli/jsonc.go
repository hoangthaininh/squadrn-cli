package cli

import (
	"errors"
	"strings"
)

// jsonc edits one top-level member of a JSON-with-comments document, such as the
// settings.json of VS Code, and keeps every other byte: comments, order, trailing commas.

var errJSONC = errors.New("not a JSON object")

// jsoncMember is where a top-level member sits: from its key to the end of its value, and
// the end of the comma after it, when there is one.
type jsoncMember struct {
	key                       string
	start, valueStart, valEnd int
	commaEnd                  int // -1 without a comma
}

type jsoncScanner struct {
	s string
	i int
}

// skip passes spaces and comments.
func (sc *jsoncScanner) skip() error {
	for sc.i < len(sc.s) {
		switch {
		case strings.ContainsRune(" \t\r\n", rune(sc.s[sc.i])):
			sc.i++
		case strings.HasPrefix(sc.s[sc.i:], "//"):
			end := strings.IndexByte(sc.s[sc.i:], '\n')
			if end < 0 {
				sc.i = len(sc.s)
			} else {
				sc.i += end + 1
			}
		case strings.HasPrefix(sc.s[sc.i:], "/*"):
			end := strings.Index(sc.s[sc.i+2:], "*/")
			if end < 0 {
				return errJSONC
			}
			sc.i += end + 4
		default:
			return nil
		}
	}
	return nil
}

// str passes a string and returns its raw text without the quotes.
func (sc *jsoncScanner) str() (string, error) {
	if sc.i >= len(sc.s) || sc.s[sc.i] != '"' {
		return "", errJSONC
	}
	start := sc.i + 1
	for j := start; j < len(sc.s); j++ {
		switch sc.s[j] {
		case '\\':
			j++
		case '"':
			sc.i = j + 1
			return sc.s[start:j], nil
		case '\n':
			return "", errJSONC
		}
	}
	return "", errJSONC
}

// value passes one value of any kind.
func (sc *jsoncScanner) value() error {
	if err := sc.skip(); err != nil {
		return err
	}
	if sc.i >= len(sc.s) {
		return errJSONC
	}
	switch sc.s[sc.i] {
	case '"':
		_, err := sc.str()
		return err
	case '{', '[':
		depth := 0
		for sc.i < len(sc.s) {
			if err := sc.skip(); err != nil {
				return err
			}
			if sc.i >= len(sc.s) {
				break
			}
			switch sc.s[sc.i] {
			case '"':
				if _, err := sc.str(); err != nil {
					return err
				}
				continue
			case '{', '[':
				depth++
			case '}', ']':
				depth--
			}
			sc.i++
			if depth == 0 {
				return nil
			}
		}
		return errJSONC
	}
	start := sc.i
	for sc.i < len(sc.s) && !strings.ContainsRune(",}] \t\r\n/", rune(sc.s[sc.i])) {
		sc.i++
	}
	if sc.i == start {
		return errJSONC
	}
	return nil
}

// jsoncMembers lists the top-level members of an object, and the offset of its closing
// brace. An empty document is an empty object.
func jsoncMembers(s string) ([]jsoncMember, int, error) {
	sc := &jsoncScanner{s: s}
	if err := sc.skip(); err != nil {
		return nil, 0, err
	}
	if sc.i >= len(s) || s[sc.i] != '{' {
		return nil, 0, errJSONC
	}
	sc.i++
	var members []jsoncMember
	for {
		if err := sc.skip(); err != nil {
			return nil, 0, err
		}
		if sc.i >= len(s) {
			return nil, 0, errJSONC
		}
		if s[sc.i] == '}' {
			end := sc.i
			sc.i++
			if err := sc.skip(); err != nil || sc.i != len(s) {
				return nil, 0, errJSONC
			}
			return members, end, nil
		}
		m := jsoncMember{start: sc.i, commaEnd: -1}
		key, err := sc.str()
		if err != nil {
			return nil, 0, err
		}
		m.key = key
		if err := sc.skip(); err != nil {
			return nil, 0, err
		}
		if sc.i >= len(s) || s[sc.i] != ':' {
			return nil, 0, errJSONC
		}
		sc.i++
		if err := sc.skip(); err != nil {
			return nil, 0, err
		}
		m.valueStart = sc.i
		if err := sc.value(); err != nil {
			return nil, 0, err
		}
		m.valEnd = sc.i
		if err := sc.skip(); err != nil {
			return nil, 0, err
		}
		if sc.i < len(s) && s[sc.i] == ',' {
			sc.i++
			m.commaEnd = sc.i
		} else if sc.i >= len(s) || s[sc.i] != '}' {
			return nil, 0, errJSONC
		}
		members = append(members, m)
	}
}

// jsoncGet returns the raw value of the top-level key, as written.
func jsoncGet(s, key string) (string, bool, error) {
	members, _, err := jsoncMembers(s)
	if err != nil {
		return "", false, err
	}
	for _, m := range members {
		if m.key == key {
			return s[m.valueStart:m.valEnd], true, nil
		}
	}
	return "", false, nil
}

// jsoncSet sets the top-level key to value, a JSON encoding: in place when the key exists,
// otherwise as a new last member on its own line, indented like the member before it.
func jsoncSet(s, key, value string) (string, error) {
	if strings.TrimSpace(s) == "" {
		s = "{}\n"
	}
	members, end, err := jsoncMembers(s)
	if err != nil {
		return "", err
	}
	for _, m := range members {
		if m.key == key {
			return s[:m.valueStart] + value + s[m.valEnd:], nil
		}
	}
	member := `"` + key + `": ` + value
	if len(members) == 0 {
		return s[:end] + "\n  " + member + "\n" + s[end:], nil
	}
	last := members[len(members)-1]
	indent := lineIndent(s, last.start)
	if last.commaEnd >= 0 { // a trailing comma: keep the style
		return s[:last.commaEnd] + "\n" + indent + member + "," + s[last.commaEnd:], nil
	}
	return s[:last.valEnd] + ",\n" + indent + member + s[last.valEnd:], nil
}

// jsoncRemove removes the top-level key, its comma and its line when the member was alone
// on it.
func jsoncRemove(s, key string) (string, bool, error) {
	members, _, err := jsoncMembers(s)
	if err != nil {
		return "", false, err
	}
	for i, m := range members {
		if m.key != key {
			continue
		}
		start, stop := m.start, m.valEnd
		switch {
		case m.commaEnd >= 0:
			stop = m.commaEnd
		case i > 0 && members[i-1].commaEnd >= 0:
			start = members[i-1].commaEnd - 1 // the previous member's comma goes too
		}
		// Take the whole line when nothing else is on it.
		lineStart := strings.LastIndexByte(s[:start], '\n') + 1
		if strings.TrimSpace(s[lineStart:start]) == "" {
			rest := s[stop:]
			if nl := strings.IndexByte(rest, '\n'); nl >= 0 && strings.TrimSpace(rest[:nl]) == "" {
				start, stop = lineStart, stop+nl+1
			}
		}
		return s[:start] + s[stop:], true, nil
	}
	return s, false, nil
}

// lineIndent is the leading space of the line that holds offset at.
func lineIndent(s string, at int) string {
	lineStart := strings.LastIndexByte(s[:at], '\n') + 1
	line := s[lineStart:at]
	return line[:len(line)-len(strings.TrimLeft(line, " \t"))]
}
