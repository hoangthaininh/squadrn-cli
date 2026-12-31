package shim

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

const sampleProfile = `schema = 1
[account.acme-claude]
agent = "claude"
plan  = "max"
auth  = "subscription"
[account.home-claude]
agent = "claude"
plan  = "max"
auth  = "subscription"
[account.acme-codex]
agent = "codex"
auth  = "subscription"
[workspace.acme]
dir    = "~/work/acme"
claude = "acme-claude"
codex  = "acme-codex"
[workspace.acme.agent]
tier = "fast"
[workspace.acme-old]
dir    = "~/work/acme-old"
claude = "acme-claude"
[workspace.home]
dir    = "~/code"
claude = "home-claude"
[tier.claude.max]
fast = "haiku"
balanced = "sonnet"
deep = "opus"
[tier.codex]
fast = "gpt-6-luna"
balanced = "gpt-6.2-sol"
deep = "gpt-6.2-sol"
`

// fixture is a machine with squadrn set up under a temporary HOME: a profile, synced
// account folders and workspace settings, the shim folder and a fake real agent on PATH.
type fixture struct {
	t    testing.TB
	home string
	dirs xdg.Dirs
	bin  string // holds the fake real claude and codex
	self string
	env  map[string]string
}

func newFixture(t testing.TB) *fixture {
	t.Helper()
	home := t.TempDir()
	f := &fixture{t: t, home: home, bin: filepath.Join(home, "bin"), env: map[string]string{"HOME": home, "TERM": "xterm"}}
	f.dirs = xdg.DirsFor(home, f.getenv)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	f.self = self
	f.write(filepath.Join(f.dirs.Config, "profile", "squadrn.toml"), sampleProfile, 0o600)
	f.write(f.snapshot(), sampleProfile, 0o600)
	for _, name := range []string{"claude", "codex"} {
		f.write(filepath.Join(f.bin, name), "#!/bin/sh\n", 0o755)
		f.link(f.self, filepath.Join(agent.ShimDir(f.dirs), name))
	}
	for _, a := range []profile.Account{
		{Name: "acme-claude", Agent: profile.AgentClaude}, {Name: "home-claude", Agent: profile.AgentClaude},
		{Name: "acme-codex", Agent: profile.AgentCodex},
	} {
		f.mkdir(f.accountDir(a))
	}
	for _, ws := range []string{"acme", "acme-old", "home"} {
		f.write(agent.SettingsFile(f.dirs, ws), "{}", 0o600)
	}
	for _, d := range []string{"work/acme/api", "work/acme-old", "code/app", "elsewhere"} {
		f.mkdir(filepath.Join(home, d))
	}
	f.env["PATH"] = agent.ShimDir(f.dirs) + ":" + f.bin + ":/usr/bin:/bin"
	return f
}

// accountDir is the folder agent a uses.
func (f *fixture) accountDir(a profile.Account) string {
	return agent.Homes{Dirs: f.dirs}.Dir(a)
}

func (f *fixture) getenv(k string) string { return f.env[k] }

func (f *fixture) environ() []string {
	var out []string
	for k, v := range f.env {
		out = append(out, k+"="+v)
	}
	return out
}

func (f *fixture) mkdir(path string) {
	f.t.Helper()
	if err := os.MkdirAll(path, 0o700); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) write(path, content string, mode os.FileMode) {
	f.t.Helper()
	f.mkdir(filepath.Dir(path))
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) link(target, path string) {
	f.t.Helper()
	f.mkdir(filepath.Dir(path))
	if err := os.Symlink(target, path); err != nil {
		f.t.Fatal(err)
	}
}

type execCall struct {
	path string
	argv []string
	env  map[string]string
}

// process returns a run of the shim as name, from dir under HOME, recording its exec.
func (f *fixture) process(name, dir string, args ...string) (process, *execCall) {
	call := &execCall{}
	return process{
		Request: Request{
			Agent: name, Args: args, Environ: f.environ(), Getenv: f.getenv,
			Cwd: filepath.Join(f.home, dir), Self: f.self, StdoutTTY: true, Version: "1.0.0",
		},
		exec: func(path string, argv, env []string) error {
			call.path, call.argv, call.env = path, argv, map[string]string{}
			for _, kv := range env {
				k, v, _ := strings.Cut(kv, "=")
				call.env[k] = v
			}
			return nil
		},
	}, call
}

// snapshot is the approved squadrn.toml the shim reads, as sync writes it (ADR 0037).
func (f *fixture) snapshot() string {
	return state.SnapshotPath(f.dirs.State, filepath.Join(f.dirs.Config, "profile"))
}
