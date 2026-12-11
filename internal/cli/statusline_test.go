package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	ratelimit "github.com/hoangthaininh/squadrn-cli/internal/usage"
)

func TestWindowParts_FormatsAndMarks(t *testing.T) {
	now := time.Date(2026, 1, 1, 10, 0, 0, 0, time.Local)
	reset := time.Date(2026, 1, 1, 14, 30, 0, 0, time.Local)
	mark := func(s string) string { return "<" + s + ">" }
	tests := []struct {
		name string
		r    ratelimit.Reading
		want []string
	}{
		{"both under the mark", ratelimit.Reading{
			FiveHour: &ratelimit.Window{UsedPercent: 23.9, ResetsAt: reset},
			SevenDay: &ratelimit.Window{UsedPercent: 41.2, ResetsAt: reset.Add(72 * time.Hour)},
		}, []string{"5h 23% ↻14:30", "7d 41%"}},
		{"5h at the mark", ratelimit.Reading{
			FiveHour: &ratelimit.Window{UsedPercent: 85, ResetsAt: reset},
			SevenDay: &ratelimit.Window{UsedPercent: 84.99},
		}, []string{"<⚠ 5h 85% ↻14:30>", "7d 84%"}},
		{"only 7d, full", ratelimit.Reading{SevenDay: &ratelimit.Window{UsedPercent: 100}}, []string{"<⚠ 7d 100%>"}},
		{"5h without a reset time", ratelimit.Reading{FiveHour: &ratelimit.Window{UsedPercent: 5}}, []string{"5h 5%"}},
		{"5h already reset", ratelimit.Reading{FiveHour: &ratelimit.Window{UsedPercent: 95, ResetsAt: now}}, []string{"5h 0%"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := windowParts(tt.r, 85, now, mark)
			if strings.Join(got, "|") != strings.Join(tt.want, "|") {
				t.Errorf("windowParts = %q, want %q", got, tt.want)
			}
		})
	}
}

// statusEnv is a squadrn home with a Claude account folder, for running statusline.
func statusEnv(t *testing.T, extra map[string]string) (home string, getenv func(string) string) {
	t.Helper()
	home = t.TempDir()
	env := map[string]string{
		"HOME":              home,
		"SQUADRN_WORKSPACE": "acme",
		"CLAUDE_CONFIG_DIR": filepath.Join(home, ".local", "share", "squadrn", "accounts", "claude", "acme-claude"),
	}
	for k, v := range extra {
		env[k] = v
	}
	return home, func(k string) string { return env[k] }
}

func runStatus(t *testing.T, input string, getenv func(string) string, args ...string) string {
	t.Helper()
	in := tempFile(t, "in")
	if _, err := in.WriteString(input); err != nil {
		t.Fatal(err)
	}
	if _, err := in.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	stdout, stderr := tempFile(t, "out"), tempFile(t, "err")
	if code := Execute(append([]string{"statusline"}, args...), in, stdout, stderr, getenv); code != 0 {
		t.Fatalf("statusline = %d", code)
	}
	if e := readFile(t, stderr); e != "" {
		t.Fatalf("stderr = %q", e)
	}
	return readFile(t, stdout)
}

const sessionWithLimits = `{"rate_limits":{"five_hour":{"used_percentage":90,"resets_at":4102444800},"seven_day":{"used_percentage":41.2,"resets_at":4102444800}}}`

func TestStatusline_ColorFollowsTheFlagsAsForATerminal(t *testing.T) {
	_, getenv := statusEnv(t, map[string]string{"TZ": "UTC"})
	if out := runStatus(t, sessionWithLimits, getenv); !strings.Contains(out, "\x1b[33m⚠ 5h 90%") {
		t.Errorf("default output = %q, want the marked window yellow", out)
	}
	for _, tc := range []struct {
		args []string
		env  map[string]string
	}{
		{[]string{"--no-color"}, nil},
		{[]string{"--color", "never"}, nil},
		{nil, map[string]string{"NO_COLOR": "1"}},
		{nil, map[string]string{"TERM": "dumb"}},
	} {
		_, getenv := statusEnv(t, tc.env)
		if out := runStatus(t, sessionWithLimits, getenv, tc.args...); strings.Contains(out, "\x1b[") || !strings.Contains(out, "⚠ 5h 90%") {
			t.Errorf("%v %v: output = %q, want the mark without color", tc.args, tc.env, out)
		}
	}
}

func TestStatusline_UsageWarnFromConfig(t *testing.T) {
	home, getenv := statusEnv(t, map[string]string{"NO_COLOR": "1"})
	if err := os.MkdirAll(filepath.Join(home, ".config", "squadrn"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".config", "squadrn", "config.toml"), []byte("usage_warn = 40\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out := runStatus(t, sessionWithLimits, getenv); !strings.Contains(out, "⚠ 7d 41%") {
		t.Errorf("output = %q, want 7d marked at usage_warn = 40", out)
	}
	if err := os.WriteFile(filepath.Join(home, ".config", "squadrn", "config.toml"), []byte("usage_warn = 400\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out := runStatus(t, sessionWithLimits, getenv); !strings.Contains(out, "⚠ 5h") || strings.Contains(out, "⚠ 7d") {
		t.Errorf("output = %q, want the default mark when config.toml is invalid", out)
	}
}

func TestStatusline_OversizedOrBrokenInputKeepsThePlainLine(t *testing.T) {
	home, getenv := statusEnv(t, nil)
	big := sessionWithLimits[:len(sessionWithLimits)-1] + `,"pad":"` + strings.Repeat("x", maxStatusInput) + `"}`
	for name, input := range map[string]string{"oversized": big, "garbage": "\x00not json", "empty": ""} {
		if out := runStatus(t, input, getenv); out != "acme (acme-claude)\n" {
			t.Errorf("%s: output = %q", name, out)
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".local", "state", "squadrn", "usage")); !os.IsNotExist(err) {
		t.Errorf("a reading was stored from input without one: %v", err)
	}
}
