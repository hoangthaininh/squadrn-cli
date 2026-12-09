package cli

import (
	"runtime/debug"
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
		if _, ok := updateCommands[got]; ok != c.hasUpdate {
			t.Errorf("%s: update command present = %v, want %v", c.name, ok, c.hasUpdate)
		}
	}
}
