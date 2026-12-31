package shim

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

const claudeOnly = "schema = 1\n[account.solo]\nagent = \"claude\"\nauth = \"subscription\"\n"

func TestNotInstalled(t *testing.T) {
	for _, tt := range []struct {
		name, profile string
		set           func(*Request, map[string]string)
		want          string
		exit          int
	}{
		{"not needed", claudeOnly, nil, "agent.not_installed", 127},
		{"needed", "", nil, "dependency.missing", 4},
		{"needed, without squadrn", "", func(_ *Request, env map[string]string) { env["SQUADRN_DISABLE"] = "1" }, "agent.not_installed", 127},
		{"broken profile", "schema = ", nil, "dependency.missing", 4},
		{"sqd run", claudeOnly, func(r *Request, _ map[string]string) { r.Explicit = true }, "dependency.missing", 4},
		{"an editor", claudeOnly, func(r *Request, _ map[string]string) { r.Editor = true }, "dependency.missing", 4},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			if tt.profile != "" {
				f.write(f.snapshot(), tt.profile, 0o600)
			}
			f.env["PATH"] = agent.ShimDir(f.dirs) + ":/nonexistent"
			pr, _ := f.process("codex", "elsewhere")
			if tt.set != nil {
				tt.set(&pr.Request, f.env)
			}
			if code := codeOf(pr.run()); code != tt.want || msg.ExitCode(code) != tt.exit {
				t.Errorf("run() = %s (%d), want %s (%d)", code, msg.ExitCode(code), tt.want, tt.exit)
			}
		})
	}
}

// Said once on a machine, on a terminal, and only for a session of an agent the profile has no
// account for.
func TestUnmanaged(t *testing.T) {
	const hint = "codex runs without squadrn: your profile has no codex account. To add one: "
	for _, tt := range []struct {
		name, profile, dir string
		args               []string
		set                func(*Request, map[string]string)
		want               string
	}{
		{"accounts of another agent", claudeOnly, "elsewhere", nil, nil, "sqd account add codex <name>"},
		{"no accounts", "schema = 1\n", "elsewhere", []string{"fix it"}, nil, "sqd init"},
		{"an account", "", "elsewhere", nil, nil, ""},
		{"no session", claudeOnly, "elsewhere", []string{"login"}, nil, ""},
		{"stdout to a file", claudeOnly, "elsewhere", nil, func(r *Request, _ map[string]string) { r.StdoutTTY = false }, ""},
		{"stderr to a file", claudeOnly, "elsewhere", nil, func(r *Request, _ map[string]string) { r.StderrTTY = false }, ""},
		{"without squadrn", claudeOnly, "elsewhere", nil, func(_ *Request, env map[string]string) { env["SQUADRN_DISABLE"] = "1" }, ""},
		{"nested", claudeOnly, "elsewhere", nil, func(_ *Request, env map[string]string) { env["SQUADRN_SHIM_DEPTH"] = "1" }, ""},
		{"an editor", claudeOnly, "elsewhere", nil, func(r *Request, _ map[string]string) { r.Editor = true }, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			if tt.profile != "" {
				f.write(f.snapshot(), tt.profile, 0o600)
			}
			start := func() string {
				pr, _ := f.process("codex", tt.dir)
				pr.Args, pr.StdoutTTY, pr.StderrTTY = tt.args, true, true
				if tt.set != nil {
					tt.set(&pr.Request, f.env)
				}
				_, stderr := captureStderr(t, func() int { mustRun(t, pr); return 0 })
				return stderr
			}
			first := start()
			if tt.want == "" && first != "" || tt.want != "" && first != hint+tt.want+"\n" {
				t.Fatalf("stderr = %q, want %q", first, tt.want)
			}
			if again := start(); again != "" {
				t.Errorf("the second start said %q", again)
			}
			if _, err := os.Stat(filepath.Join(f.dirs.State, "hinted", "codex")); (err == nil) != (tt.want != "") {
				t.Errorf("marker: %v", err)
			}
		})
	}
}

// What cannot be noted is not said: else it would come at every start.
func TestUnmanaged_StateNotWritable(t *testing.T) {
	f := newFixture(t)
	f.write(f.snapshot(), claudeOnly, 0o600)
	f.write(filepath.Join(f.dirs.State, "hinted"), "a file", 0o600)
	pr, _ := f.process("codex", "elsewhere")
	pr.StdoutTTY, pr.StderrTTY = true, true
	if _, stderr := captureStderr(t, func() int { mustRun(t, pr); return 0 }); strings.TrimSpace(stderr) != "" {
		t.Errorf("stderr = %q", stderr)
	}
}
