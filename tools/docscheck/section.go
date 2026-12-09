package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"regexp"
	"strings"
)

var (
	errNoSection    = errors.New("no heading with this text")
	errManySections = errors.New("more than one heading with this text")
)

// atxHeading is a Markdown heading line: up to three spaces, one to six #, a space, the
// text, and optional closing #s.
var atxHeading = regexp.MustCompile(`^ {0,3}(#{1,6})[ \t]+(.*?)(?:[ \t]+#+)?[ \t]*$`)

// fence opens or closes a fenced code block: three or more backticks or tildes. Any indent is
// taken, since the docs nest code blocks in steps and tabs deeper than Markdown's three spaces.
var fence = regexp.MustCompile("^[ \t]*(`{3,}|~{3,})")

type heading struct {
	line, level int
	text        string
}

// headings lists the headings of a Markdown page, leaving out lines inside fenced code blocks,
// where "#" starts a comment, and quoted lines, which the pages use for their banner.
func headings(lines []string) []heading {
	var out []heading
	open := "" // the fence that opened the current code block
	for i, line := range lines {
		if m := fence.FindStringSubmatch(line); m != nil {
			switch {
			case open == "":
				open = m[1]
			case m[1][0] == open[0] && len(m[1]) >= len(open) && strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), m[1][:1])) == "":
				open = ""
			}
			continue
		}
		if open != "" {
			continue
		}
		if m := atxHeading.FindStringSubmatch(line); m != nil {
			out = append(out, heading{line: i, level: len(m[1]), text: strings.TrimSpace(m[2])})
		}
	}
	return out
}

// cut returns the section of page under the heading whose text is exactly title: the heading
// line and everything up to the next heading of the same or a higher level, so its
// subsections are part of it.
func cut(page []byte, title string) (string, error) {
	lines := strings.Split(strings.ReplaceAll(string(page), "\r\n", "\n"), "\n")
	all := headings(lines)
	found := -1
	for i, h := range all {
		if h.text != title {
			continue
		}
		if found >= 0 {
			return "", errManySections
		}
		found = i
	}
	if found < 0 {
		return "", errNoSection
	}
	start, end := all[found].line, len(lines)
	for _, h := range all[found+1:] {
		if h.level <= all[found].level {
			end = h.line
			break
		}
	}
	return strings.Join(lines[start:end], "\n"), nil
}

// normalize makes a section comparable across changes in whitespace only: each line trimmed,
// runs of spaces and tabs made one space, blank lines dropped.
func normalize(section string) string {
	var out []string
	for line := range strings.SplitSeq(strings.ReplaceAll(section, "\r\n", "\n"), "\n") {
		if fields := strings.Fields(line); len(fields) > 0 {
			out = append(out, strings.Join(fields, " "))
		}
	}
	return strings.Join(out, "\n")
}

// hashOf is the hash docs.toml records for a normalized section.
func hashOf(normalized string) string {
	sum := sha256.Sum256([]byte(normalized))
	return "sha256:" + hex.EncodeToString(sum[:])
}
