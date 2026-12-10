package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// excludeFilters reads changelog.filters.exclude of .goreleaser.yaml: one single-quoted
// pattern per line, between "exclude:" and "groups:".
func excludeFilters(t *testing.T) []*regexp.Regexp {
	t.Helper()
	data, err := os.ReadFile("../../.goreleaser.yaml")
	if err != nil {
		t.Fatal(err)
	}
	_, rest, ok := strings.Cut(string(data), "\n    exclude:\n")
	block, _, ok2 := strings.Cut(rest, "\n  groups:\n")
	if !ok || !ok2 {
		t.Fatal(".goreleaser.yaml has no changelog.filters.exclude before changelog.groups")
	}
	var out []*regexp.Regexp
	for _, line := range strings.Split(block, "\n") {
		p, ok := strings.CutPrefix(strings.TrimSpace(line), "- '")
		if !ok {
			continue
		}
		out = append(out, regexp.MustCompile(strings.TrimSuffix(p, "'")))
	}
	if len(out) == 0 {
		t.Fatal("no exclude filters")
	}
	return out
}

// TestChangelogFilters: maintenance types, and the ci, docscheck and scripts scopes of any type, stay
// out of the notes; GoReleaser drops a commit whose subject matches any exclude pattern.
func TestChangelogFilters(t *testing.T) {
	filters := excludeFilters(t)
	excluded := func(subject string) bool {
		for _, re := range filters {
			if re.MatchString(subject) {
				return true
			}
		}
		return false
	}
	for _, s := range []string{
		"chore: bump", "ci: cache", "test(shim): more", "build(deps): bump x", "style: fmt", "refactor(cli): split",
		"ci(release): group notes", "fix(ci): keep the check", "feat(docscheck): compare", "docs(docscheck): note",
		"fix(ci)!: rename a job", "fix(scripts): widen a column",
	} {
		if !excluded(s) {
			t.Errorf("%q is in the notes", s)
		}
	}
	for _, s := range []string{
		"feat(cli): add init", "fix(install): explain", "feat(release)!: rename", "docs: guide", "perf(shim): faster",
		"fix(cicd): kept", "feat: scaffold", "fix(release): mention ci(x) later", "fix(scriptsx): kept",
	} {
		if excluded(s) {
			t.Errorf("%q is left out of the notes", s)
		}
	}
}
