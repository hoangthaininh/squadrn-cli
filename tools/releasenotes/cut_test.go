package main

import (
	"errors"
	"strings"
	"testing"
)

func TestNextVersion(t *testing.T) {
	tags := []string{"v0.1.0-rc.1", "v0.1.0", "v0.2.0", "v0.3.0-rc.1"}
	tests := []struct {
		name, unreleased string
		tags             []string
		want             string
	}{
		{"fixes only", "### Fixed\n\n- a bug\n", tags, "v0.2.1"},
		{"security only", "### Security\n\n- a hole\n", tags, "v0.2.1"},
		{"compatibility only", "### Compatibility\n\n- Tested with Claude Code 2.1.350.\n", tags, "v0.2.1"},
		{"added", "### Added\n\n- a flag\n", tags, "v0.3.0"},
		{"changed", "### Fixed\n- x\n### Changed\n- y\n", tags, "v0.3.0"},
		{"breaking before 1.0", "### Fixed\n- `--foo` renamed (breaking)\n", tags, "v0.3.0"},
		{"breaking from 1.0", "### Breaking\n- gone\n", []string{"v1.4.2"}, "v2.0.0"},
		{"added from 1.0", "### Added\n- new\n", []string{"v1.4.2"}, "v1.5.0"},
		{"first release", "### Added\n- all\n", []string{"v0.1.0-rc.1"}, "v0.1.0"},
	}
	for _, tt := range tests {
		if got := nextVersion(tt.unreleased, tt.tags); got != tt.want {
			t.Errorf("%s: nextVersion = %s, want %s", tt.name, got, tt.want)
		}
	}
}

const sample = `# Changelog

Intro.

## [Unreleased]

### Fixed

- a bug

## [0.2.0] - 2026-12-15

### Added

- a thing

[Unreleased]: https://github.com/hoangthaininh/squadrn-cli/compare/v0.2.0...HEAD
[0.2.0]: https://github.com/hoangthaininh/squadrn-cli/compare/v0.1.0...v0.2.0
`

func TestCut_MovesTheSectionAndLinks(t *testing.T) {
	got, err := cut(sample, "v0.2.1", "v0.2.0", "2026-12-16")
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(sample, "## [Unreleased]\n\n### Fixed", "## [Unreleased]\n\n## [0.2.1] - 2026-12-16\n\n### Fixed", 1)
	want = strings.Replace(want, "[Unreleased]: https://github.com/hoangthaininh/squadrn-cli/compare/v0.2.0...HEAD",
		"[Unreleased]: https://github.com/hoangthaininh/squadrn-cli/compare/v0.2.1...HEAD\n[0.2.1]: https://github.com/hoangthaininh/squadrn-cli/compare/v0.2.0...v0.2.1", 1)
	if got != want {
		t.Errorf("cut =\n%s\nwant\n%s", got, want)
	}
	// Cutting the result again finds nothing to release.
	if _, err := cut(got, "v0.2.2", "v0.2.1", "2026-12-16"); !errors.Is(err, errNothing) {
		t.Errorf("second cut: %v, want errNothing", err)
	}
}

func TestCut_Refuses(t *testing.T) {
	empty := strings.Replace(sample, "### Fixed\n\n- a bug\n\n", "", 1)
	tests := []struct {
		name, changelog, version, want string
	}{
		{"empty unreleased", empty, "v0.2.1", "nothing under [Unreleased]"},
		{"section exists", sample, "v0.2.0", "already has a section"},
		{"no heading", strings.Replace(sample, "## [Unreleased]", "## Next", 1), "v0.2.1", "no ## [Unreleased]"},
		{"no link", strings.Replace(sample, "[Unreleased]: ", "[Next]: ", 1), "v0.2.1", "no [Unreleased]: compare link"},
	}
	for _, tt := range tests {
		if _, err := cut(tt.changelog, tt.version, "v0.2.0", "2026-12-16"); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: err = %v, want %q", tt.name, err, tt.want)
		}
	}
}

func TestCut_FirstRelease(t *testing.T) {
	got, err := cut(strings.Replace(sample, "v0.2.0...HEAD", "HEAD", 1), "v0.1.0", "", "2026-12-16")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "[0.1.0]: https://github.com/hoangthaininh/squadrn-cli/releases/tag/v0.1.0") {
		t.Errorf("cut:\n%s", got)
	}
}
