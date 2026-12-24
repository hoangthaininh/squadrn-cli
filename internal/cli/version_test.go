package cli

import (
	"runtime/debug"
	"slices"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

var (
	defaultVersion = msg.Text("version.dev", nil)
	defaultCommit  = msg.Text("version.unknown", nil)
	defaultBuiltAt = msg.Text("version.unknown", nil)
)

func TestResolveBuild_LdflagsWin(t *testing.T) {
	ld := build{version: "1.2.3", commit: "abc1234", builtAt: "2026-12-04T10:00:00Z"}
	info := &debug.BuildInfo{
		Main: debug.Module{Version: "v9.9.9"},
		Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: "fff"},
			{Key: "vcs.time", Value: "2000-01-01T00:00:00Z"},
		},
	}

	got := resolveBuild(ld, info, true)

	if got != ld {
		t.Fatalf("resolveBuild() = %+v, want %+v", got, ld)
	}
}

func TestResolveBuild_FallsBackToBuildInfo(t *testing.T) {
	tests := []struct {
		name string
		info *debug.BuildInfo
		want build
	}{
		{
			name: "go install module@version",
			info: &debug.BuildInfo{Main: debug.Module{Version: "v0.3.1"}},
			want: build{version: "0.3.1", commit: defaultCommit, builtAt: defaultBuiltAt},
		},
		{
			name: "local build with vcs stamping",
			info: &debug.BuildInfo{
				Main: debug.Module{Version: "(devel)"},
				Settings: []debug.BuildSetting{
					{Key: "vcs.revision", Value: "0123abcd"},
					{Key: "vcs.time", Value: "2026-12-04T10:00:00Z"},
					{Key: "vcs.modified", Value: "true"},
				},
			},
			want: build{version: defaultVersion, commit: "0123abcd-dirty", builtAt: "2026-12-04T10:00:00Z"},
		},
		{
			name: "clean vcs tree",
			info: &debug.BuildInfo{
				Settings: []debug.BuildSetting{
					{Key: "vcs.revision", Value: "0123abcd"},
					{Key: "vcs.modified", Value: "false"},
				},
			},
			want: build{version: defaultVersion, commit: "0123abcd", builtAt: defaultBuiltAt},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := resolveBuild(build{}, tt.info, true)
			if got != tt.want {
				t.Fatalf("resolveBuild() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestResolveBuild_DefaultsWithoutAnySource(t *testing.T) {
	want := build{version: defaultVersion, commit: defaultCommit, builtAt: defaultBuiltAt}

	got := resolveBuild(build{}, nil, false)

	if got != want {
		t.Fatalf("resolveBuild() = %+v, want %+v", got, want)
	}
}

func TestBuild_LineUsesCatalogFormat(t *testing.T) {
	b := build{version: "1.2.3", commit: "abc1234", builtAt: "2026-12-04T10:00:00Z"}

	got := b.line()

	want := "squadrn 1.2.3 (abc1234, built 2026-12-04T10:00:00Z)"
	if got != want {
		t.Fatalf("line() = %q, want %q", got, want)
	}
}

// A pre-release from the install script points at the releases page, not at the latest
// release, which it would downgrade to; a release from it names both channels, since the binary
// does not know which one it came from (ADR 0059); other installs keep their command.
func TestUpdateLines(t *testing.T) {
	const script = "curl -fsSL https://github.com/hoangthaininh/squadrn-cli/releases/latest/download/install.sh | sh"
	cases := []struct {
		method, version, cask string
		want                  []string
	}{
		{methodInstaller, "0.1.0-rc.1", "squadrn", []string{"Update with: the install script with SQUADRN_VERSION set to a version listed at https://github.com/hoangthaininh/squadrn-cli/releases"}},
		{methodInstaller, "1.2.0", "squadrn", []string{"Update from the latest channel: " + script + " -s latest", "Update from the stable channel: " + script}},
		{methodHomebrew, "1.2.0", "squadrn", []string{"Update with: brew upgrade squadrn"}},
		{methodHomebrew, "1.2.0", "squadrn@latest", []string{"Update with: brew upgrade squadrn@latest"}},
		{methodSource, "0.1.0-rc.1", "squadrn", nil},
	}
	for _, c := range cases {
		if got := updateLines(c.method, c.version, c.cask); !slices.Equal(got, c.want) {
			t.Errorf("updateLines(%s, %s) = %q; want %q", c.method, c.version, got, c.want)
		}
	}
}

// The install method decides the update line: Homebrew keeps the binary in its Cellar, a
// release build carries ldflags, anything else was built from source.
func TestInstallMethod(t *testing.T) {
	cases := []struct {
		name      string
		ldflags   string
		exe       string
		want      string
		hasUpdate bool
	}{
		{"homebrew on Apple silicon", "1.2.0", "/opt/homebrew/Cellar/squadrn/1.2.0/bin/squadrn", "homebrew", true},
		{"homebrew on Linux", "1.2.0", "/home/linuxbrew/.linuxbrew/Cellar/squadrn/1.2.0/bin/squadrn", "homebrew", true},
		{"homebrew cask on Apple silicon", "1.2.0", "/opt/homebrew/Caskroom/squadrn/1.2.0/squadrn", "homebrew", true},
		{"homebrew cask on Linux", "1.2.0", "/home/linuxbrew/.linuxbrew/Caskroom/squadrn/1.2.0/squadrn", "homebrew", true},
		{"latest channel cask", "1.2.0", "/opt/homebrew/Caskroom/squadrn@latest/1.2.0/squadrn", "homebrew", true},
		{"a Caskroom folder of another cask", "1.2.0", "/opt/homebrew/Caskroom/squadrn-tools/1/squadrn", "installer", true},
		{"install script", "1.2.0", "/home/you/.local/bin/squadrn", "installer", true},
		{"go install", "", "/home/you/go/bin/squadrn", "source", false},
		{"a formula built without ldflags", "", "/opt/homebrew/Cellar/squadrn/1.2.0/bin/squadrn", "homebrew", true},
		{"go build in the repo", "", "/home/you/src/squadrn-cli/squadrn", "source", false},
		{"a Cellar folder of another formula", "1.2.0", "/opt/homebrew/Cellar/squadrn-tools/1/bin/squadrn", "installer", true},
	}
	for _, c := range cases {
		got := installMethod(c.ldflags, c.exe)
		if got != c.want {
			t.Errorf("%s: installMethod = %q, want %q", c.name, got, c.want)
		}
		if lines := updateLines(got, "1.2.0", homebrewCask(c.exe)); len(lines) > 0 != c.hasUpdate {
			t.Errorf("%s: update lines = %q, want some: %v", c.name, lines, c.hasUpdate)
		}
	}
}

func TestHomebrewCask(t *testing.T) {
	for exe, want := range map[string]string{
		"/opt/homebrew/Caskroom/squadrn@latest/1.2.0/squadrn": "squadrn@latest",
		"/opt/homebrew/Caskroom/squadrn/1.2.0/squadrn":        "squadrn",
		"/opt/homebrew/Cellar/squadrn/1.2.0/bin/squadrn":      "squadrn",
	} {
		if got := homebrewCask(exe); got != want {
			t.Errorf("homebrewCask(%s) = %s, want %s", exe, got, want)
		}
	}
}
