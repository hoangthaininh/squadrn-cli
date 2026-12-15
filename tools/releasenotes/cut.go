package main

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

const repoURL = "https://github.com/hoangthaininh/squadrn-cli"

var (
	unreleasedHeading = regexp.MustCompile(`(?m)^## \[Unreleased\][ \t]*$`)
	versionHeading    = regexp.MustCompile(`(?m)^## \[`)
	bulletLine        = regexp.MustCompile(`(?m)^[ \t]*[-*] \S`)
	minorHeading      = regexp.MustCompile(`(?m)^### (Added|Changed|Removed|Deprecated|Breaking)\b`)
	breakingMark      = regexp.MustCompile(`(?mi)^### Breaking\b|\(breaking\)`)
)

// errNothing is the error of a cut with no entry under [Unreleased].
var errNothing = errors.New("CHANGELOG.md has nothing under [Unreleased] to release")

// nextVersion is the release after the newest stable tag, from what [Unreleased] holds: a
// breaking change raises the major version from 1.0 on and the minor before it; a new,
// changed, deprecated or removed behavior raises the minor; fixes alone raise the patch.
// With no stable tag yet it is v0.1.0.
func nextVersion(unreleased string, tags []string) string {
	var latest tag
	found := false
	for _, s := range tags {
		t, ok := parseTag(s)
		if !ok || t.prerelease() {
			continue
		}
		if !found || t.compare(latest) > 0 {
			latest, found = t, true
		}
	}
	if !found {
		return "v0.1.0"
	}
	v := latest.core
	switch {
	case breakingMark.MatchString(unreleased) && v[0] >= 1:
		v = [3]int{v[0] + 1, 0, 0}
	case minorHeading.MatchString(unreleased) || breakingMark.MatchString(unreleased):
		v = [3]int{v[0], v[1] + 1, 0}
	default:
		v[2]++
	}
	return fmt.Sprintf("v%d.%d.%d", v[0], v[1], v[2])
}

// unreleasedSection is the text between the [Unreleased] heading and the next version
// heading, and where that text starts and ends in changelog.
func unreleasedSection(changelog string) (body string, start, end int, err error) {
	loc := unreleasedHeading.FindStringIndex(changelog)
	if loc == nil {
		return "", 0, 0, errors.New("CHANGELOG.md has no ## [Unreleased] heading")
	}
	start = loc[1]
	end = len(changelog)
	if next := versionHeading.FindStringIndex(changelog[start:]); next != nil {
		end = start + next[0]
	}
	return changelog[start:end], start, end, nil
}

// cut turns [Unreleased] into the section of version, dated date, under a new empty
// [Unreleased], and moves the compare links: [Unreleased] now starts at version, and
// version compares with prev, the release before it ("" for the first one).
func cut(changelog, version, prev, date string) (string, error) {
	body, start, end, err := unreleasedSection(changelog)
	if err != nil {
		return "", err
	}
	if !bulletLine.MatchString(body) {
		return "", errNothing
	}
	number := strings.TrimPrefix(version, "v")
	if strings.Contains(changelog, "## ["+number+"]") {
		return "", fmt.Errorf("CHANGELOG.md already has a section for %s", number)
	}
	var b bytes.Buffer
	b.WriteString(changelog[:start])
	b.WriteString("\n\n## [" + number + "] - " + date + "\n\n")
	b.WriteString(strings.TrimLeft(body, "\n"))
	rest := changelog[end:]
	out := b.String() + rest

	oldLink := regexp.MustCompile(`(?m)^\[Unreleased\]: .*$`)
	link := "[Unreleased]: " + repoURL + "/compare/" + version + "...HEAD\n"
	if prev != "" {
		link += "[" + number + "]: " + repoURL + "/compare/" + prev + "..." + version
	} else {
		link += "[" + number + "]: " + repoURL + "/releases/tag/" + version
	}
	if !oldLink.MatchString(out) {
		return "", errors.New("CHANGELOG.md has no [Unreleased]: compare link")
	}
	return oldLink.ReplaceAllLiteralString(out, link), nil
}
