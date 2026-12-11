package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

func write(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), FileName)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoad_ReadsProfileDir(t *testing.T) {
	tests := []struct{ content, want string }{
		{`profile_dir = "~/profile"`, "/home/me/profile"},
		{`profile_dir = "/srv/profile/"`, "/srv/profile"},
		{"[gate]\ndefault_timeout = \"90s\"", ""},
		{"", ""},
	}
	for _, tt := range tests {
		c, err := Load(write(t, tt.content), "/home/me")
		if err != nil || c.ProfileDir != tt.want {
			t.Errorf("Load(%q) = %+v, %v; want %q", tt.content, c, err, tt.want)
		}
	}
}

func TestLoad_ReadsGateTimeout(t *testing.T) {
	c, err := Load(write(t, "[gate]\ndefault_timeout = \"90s\""), "/home/me")
	if err != nil || c.GateTimeout != 90*time.Second {
		t.Fatalf("Load = %+v, %v", c, err)
	}
}

func TestLoad_MissingFileIsTheDefault(t *testing.T) {
	c, err := Load(filepath.Join(t.TempDir(), FileName), "/home/me")
	if err != nil || c != (Config{UsageWarn: DefaultUsageWarn}) {
		t.Fatalf("Load(missing) = %+v, %v", c, err)
	}
}

func TestLoad_ReadsUsageWarn(t *testing.T) {
	c, err := Load(write(t, "usage_warn = 70"), "/home/me")
	if err != nil || c.UsageWarn != 70 {
		t.Fatalf("Load = %+v, %v", c, err)
	}
	c, err = Load(write(t, "require_signed = true"), "/home/me")
	if err != nil || c.UsageWarn != DefaultUsageWarn {
		t.Fatalf("Load without usage_warn = %+v, %v; want the default", c, err)
	}
}

func TestLoad_RejectsBadFiles(t *testing.T) {
	tests := []struct{ content, reason string }{
		{"profile_dir = ", "line 1, column"},
		{"profile_dir = 3", "profile_dir must be a string"},
		{`profile_dir = "relative/dir"`, "profile_dir must be an absolute path or start with ~/"},
		{"gate = 1", "gate must be a table"},
		{"[gate]\ndefault_timeout = 90", "gate.default_timeout must be a string"},
		{"[gate]\ndefault_timeout = \"soon\"", "gate.default_timeout must be a duration such as \"90s\""},
		{"[gate]\ndefault_timeout = \"181s\"", "gate.default_timeout must be more than 0s and at most 180s"},
		{"[gate]\ndefault_timeout = \"0s\"", "gate.default_timeout must be more than 0s and at most 180s"},
		// a typo must not leave a check silently off
		{"profile_dir = \"~/p\"\nrequire_sign = true", "require_sign unknown key on line 2"},
		{"[gate]\ndefault_timout = \"90s\"", "gate.default_timout unknown key on line 2"},
		{"[gate]\ncolour = \"never\"", "gate.colour unknown key on line 2"},
		// keys earlier versions reserved and never read say that they are gone
		{"[ui]\ncolor = \"never\"", "ui on line 1 is no longer read; delete it and use --color or NO_COLOR"},
		{"profile_dir = \"~/p\"\n[log]\nlevel = \"debug\"", "log on line 2 is no longer read; delete it"},
		{"[signing]\nrequired = true", "signing unknown key on line 1"},
		{"usage_warn = 0", "usage_warn must be a whole number from 1 to 100"},
		{"usage_warn = 101", "usage_warn must be a whole number from 1 to 100"},
		{"usage_warn = 85.5", "usage_warn must be a whole number from 1 to 100"},
		{`usage_warn = "85"`, "usage_warn must be a whole number from 1 to 100"},
	}
	for _, tt := range tests {
		_, err := Load(write(t, tt.content), "/home/me")
		var e *msg.Error
		if !errors.As(err, &e) || e.Code != "config.invalid" || !strings.Contains(e.Args["reason"], tt.reason) {
			t.Errorf("Load(%q) = %v, want config.invalid with %q", tt.content, err, tt.reason)
		}
	}
}

func TestLoad_UnreadableFileIsIOFailed(t *testing.T) {
	_, err := Load(t.TempDir(), "/home/me") // a directory cannot be read as a file
	var e *msg.Error
	if !errors.As(err, &e) || e.Code != "state.io_failed" {
		t.Fatalf("Load(dir) = %v, want state.io_failed", err)
	}
}
