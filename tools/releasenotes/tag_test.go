package main

import "testing"

func TestParseTag(t *testing.T) {
	for _, tc := range []struct {
		in  string
		ok  bool
		pre bool
	}{
		{"v0.1.0", true, false},
		{"v0.1.0-rc.1", true, true},
		{"v1.2.3-rc.10", true, true},
		{"0.1.0", false, false},
		{"v0.1", false, false},
		{"v01.1.0", false, false},
		{"v0.1.0-", false, false},
		{"v0.1.0-rc..1", false, false},
		{"vx.1.0", false, false},
	} {
		v, ok := parseTag(tc.in)
		if ok != tc.ok || (ok && v.prerelease() != tc.pre) {
			t.Errorf("parseTag(%q) = %+v, %v", tc.in, v, ok)
		}
	}
}

// Precedence follows semver: a pre-release comes before its release, numeric identifiers
// compare as numbers, so rc.10 follows rc.9.
func TestCompare(t *testing.T) {
	order := []string{"v0.1.0-rc.1", "v0.1.0-rc.2", "v0.1.0-rc.10", "v0.1.0", "v0.1.1-rc.1", "v0.1.1", "v0.2.0", "v1.0.0-alpha", "v1.0.0-beta", "v1.0.0"}
	for i, x := range order {
		for j, y := range order {
			a, _ := parseTag(x)
			b, _ := parseTag(y)
			want := 0
			if i < j {
				want = -1
			} else if i > j {
				want = 1
			}
			if got := a.compare(b); got != want {
				t.Errorf("compare(%s, %s) = %d, want %d", x, y, got, want)
			}
		}
	}
}

// A release is compared with the previous release, so its notes cover every pre-release
// before it; a pre-release with the tag just before it.
func TestPrevious(t *testing.T) {
	tags := []string{"v0.1.0-rc.1", "v0.1.0-rc.2", "v0.1.0", "v0.1.1-rc.1", "not-a-version", "v0.2.0-rc.1"}
	for _, tc := range []struct{ tag, want string }{
		{"v0.1.0-rc.1", ""},
		{"v0.1.0-rc.2", "v0.1.0-rc.1"},
		{"v0.1.0", ""},
		{"v0.1.1-rc.1", "v0.1.0"},
		{"v0.1.1", "v0.1.0"},
		{"v0.2.0-rc.1", "v0.1.1-rc.1"},
		{"v0.2.0", "v0.1.0"},
	} {
		got, err := previous(tc.tag, tags)
		if err != nil || got != tc.want {
			t.Errorf("previous(%s) = %q, %v; want %q", tc.tag, got, err, tc.want)
		}
	}
	if _, err := previous("main", tags); err == nil {
		t.Error("previous accepted a tag that is not a version")
	}
}

// The first release has no previous one, as v0.1.0 skips its pre-releases: the commit list
// starts at the root commit, not at the pre-release GoReleaser would find on its own.
func TestSince(t *testing.T) {
	prev, err := previous("v0.1.0", []string{"v0.1.0-rc.1", "v0.1.0-rc.2"})
	if err != nil || prev != "" {
		t.Fatalf("previous(v0.1.0) = %q, %v; want none", prev, err)
	}
	if got, err := since(prev, []string{"c6bf0d1"}); err != nil || got != "c6bf0d1" {
		t.Errorf("since(none) = %q, %v; want the root commit", got, err)
	}
	if got, err := since("v0.1.0", []string{"c6bf0d1"}); err != nil || got != "v0.1.0" {
		t.Errorf("since(v0.1.0) = %q, %v; want the tag", got, err)
	}
	for _, roots := range [][]string{nil, {"a", "b"}} {
		if _, err := since("", roots); err == nil {
			t.Errorf("since accepted %d root commits", len(roots))
		}
	}
}
