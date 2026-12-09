package main

import (
	"fmt"
	"strconv"
	"strings"
)

// tag is a release tag vMAJOR.MINOR.PATCH with an optional pre-release such as -rc.1.
type tag struct {
	core [3]int
	pre  []string
}

func (t tag) prerelease() bool { return len(t.pre) > 0 }

// parseTag reads a release tag as release.yml accepts it; numbers have no leading zeros and
// pre-release identifiers are not empty, as semver requires.
func parseTag(s string) (tag, bool) {
	rest, ok := strings.CutPrefix(s, "v")
	if !ok {
		return tag{}, false
	}
	core, pre, hasPre := strings.Cut(rest, "-")
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return tag{}, false
	}
	var t tag
	for i, p := range parts {
		n, ok := number(p)
		if !ok {
			return tag{}, false
		}
		t.core[i] = n
	}
	if hasPre {
		t.pre = strings.Split(pre, ".")
		for _, id := range t.pre {
			if id == "" || strings.Trim(id, "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ-") != "" {
				return tag{}, false
			}
		}
	}
	return t, true
}

func number(s string) (int, bool) {
	if s == "" || (len(s) > 1 && s[0] == '0') || strings.Trim(s, "0123456789") != "" {
		return 0, false
	}
	n, err := strconv.Atoi(s)
	return n, err == nil
}

// compare orders two tags by semver precedence: -1, 0 or +1.
func (t tag) compare(u tag) int {
	for i := range t.core {
		if c := cmpInt(t.core[i], u.core[i]); c != 0 {
			return c
		}
	}
	switch {
	case !t.prerelease() && !u.prerelease():
		return 0
	case !t.prerelease():
		return 1
	case !u.prerelease():
		return -1
	}
	for i := 0; i < len(t.pre) && i < len(u.pre); i++ {
		if c := cmpIdent(t.pre[i], u.pre[i]); c != 0 {
			return c
		}
	}
	return cmpInt(len(t.pre), len(u.pre))
}

// cmpIdent compares pre-release identifiers: numbers as numbers and before words.
func cmpIdent(a, b string) int {
	na, aNum := number(a)
	nb, bNum := number(b)
	switch {
	case aNum && bNum:
		return cmpInt(na, nb)
	case aNum:
		return -1
	case bNum:
		return 1
	}
	return strings.Compare(a, b)
}

func cmpInt(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// previous is the tag the notes of current start from: the newest older release for a
// release, so its notes cover every pre-release since the last one; the newest older tag
// of any kind for a pre-release. "" when there is none, for the first release.
func previous(current string, tags []string) (string, error) {
	cur, ok := parseTag(current)
	if !ok {
		return "", fmt.Errorf("%q is not a release tag such as v0.1.0 or v0.1.0-rc.1", current)
	}
	best, bestTag := "", tag{}
	for _, s := range tags {
		t, ok := parseTag(s)
		if !ok || t.compare(cur) >= 0 || (!cur.prerelease() && t.prerelease()) {
			continue
		}
		if best == "" || t.compare(bestTag) > 0 {
			best, bestTag = s, t
		}
	}
	return best, nil
}
