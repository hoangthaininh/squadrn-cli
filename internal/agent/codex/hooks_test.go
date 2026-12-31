package codex

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
)

// Codex asks every user to review a hook again when its definition changes. Changing this text
// is a change users see: note it in the changelog.
func TestHooks_DefinitionsStayAsReviewed(t *testing.T) {
	track := func(more string) string {
		return `{"hooks":[{"type":"command","command":"test -x '/opt/squadrn' && '/opt/squadrn' internal hook track-codex-session; true",` + more + `}]}`
	}
	want := map[string]string{
		"SessionStart": track(`"timeout":10,"async":true`), "UserPromptSubmit": track(`"timeout":10,"async":true`),
		"PermissionRequest": track(`"timeout":10,"async":true`), "PostToolUse": track(`"timeout":10,"async":true`),
		"Stop": track(`"timeout":10,"async":true`), "Interrupt": track(`"timeout":3,"async":true`), "SessionEnd": track(`"timeout":3`),
		"PreToolUse": `{"matcher":"Bash","hooks":[{"type":"command","command":"test -x '/opt/squadrn' || echo 'error: squadrn hook cannot run, /opt/squadrn is missing; reinstall squadrn and restart the session' >&2; '/opt/squadrn' internal hook guard-bash || exit 2","timeout":10}]}`,
	}
	hooks := New(agent.Homes{Dirs: planDirs}, nil, agent.Host{Binary: "/opt/squadrn"}).hooks()
	for _, h := range hooks {
		if got := string(h.json()); got != want[h.event] {
			t.Errorf("%s:\n%s\nwant\n%s", h.event, got, want[h.event])
		}
	}
	if len(hooks) != len(want) {
		t.Errorf("%d hooks, want %d", len(hooks), len(want))
	}
}

// The commands in the shells people log in with. The guard's: it passes, it blocks, and it blocks
// with a reason when squadrn is gone. A path may hold a space or a quote.
func TestHooks_CommandsInEachShell(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "it's here")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(dir, "squadrn")
	if err := os.WriteFile(binary, []byte("#!/bin/sh\necho \"$*\" >&2\nexit ${CODE:-0}\n"), 0o700); err != nil { //nolint:gosec // a stand-in
		t.Fatal(err)
	}
	run := func(shell, binary, code string) (int, string) {
		c := New(agent.Homes{Dirs: planDirs}, nil, agent.Host{Binary: binary})
		cmd := exec.Command(shell, "-c", c.hooks()[0].group.Hooks[0].Command)
		cmd.Env = append(os.Environ(), "CODE="+code)
		var stderr strings.Builder
		cmd.Stderr = &stderr
		_ = cmd.Run()
		return cmd.ProcessState.ExitCode(), stderr.String()
	}
	for _, shell := range []string{"sh", "bash", "zsh", "dash", "fish"} {
		if _, err := exec.LookPath(shell); err != nil {
			continue
		}
		if code, out := run(shell, binary, "0"); code != 0 || out != "internal hook guard-bash\n" {
			t.Errorf("%s: pass = %d, %q", shell, code, out)
		}
		if code, _ := run(shell, binary, "2"); code != 2 {
			t.Errorf("%s: block = %d", shell, code)
		}
		for _, b := range []string{binary, binary + "-gone"} {
			c := New(agent.Homes{Dirs: planDirs}, nil, agent.Host{Binary: b})
			cmd := exec.Command(shell, "-c", c.hooks()[1].group.Hooks[0].Command)
			cmd.Env = append(os.Environ(), "CODE=2")
			if out, err := cmd.Output(); err != nil || len(out) != 0 {
				t.Errorf("%s: tracking with %s: %v, %q; it must never fail or print", shell, filepath.Base(b), err, out)
			}
		}
		if code, out := run(shell, binary+"-gone", "0"); code != 2 || !strings.HasPrefix(out, "error: squadrn hook cannot run") {
			t.Errorf("%s: missing = %d, %q", shell, code, out)
		}
	}
}

func TestHooksToReview(t *testing.T) {
	c := New(agent.Homes{Dirs: planDirs}, nil, agent.Host{Binary: "/opt/squadrn"})
	guard := string(c.hooks()[0].json())
	reviewed := func(i string) string { // HOME stands for the account's folder
		return "[hooks.state.\"HOME/hooks.json:pre_tool_use:" + i + ":0\"]\ntrusted_hash = \"sha256:1\"\n"
	}
	for _, tt := range []struct {
		name, hooks, config string
		want                int
	}{
		{"no file", "", "", 0},
		{"new", `{"hooks":{"PreToolUse":[` + guard + `]}}`, "", 1},
		{"reviewed", `{"hooks":{"PreToolUse":[` + guard + `]}}`, reviewed("0"), 0},
		{"after the user's own, which alone is reviewed", `{"hooks":{"PreToolUse":[{"hooks":[]},` + guard + `]}}`, reviewed("0"), 1},
		{"after the user's own, reviewed", `{"hooks":{"PreToolUse":[{"hooks":[]},` + guard + `]}}`, reviewed("1"), 0},
		{"a project's is reviewed, not this one", `{"hooks":{"PreToolUse":[` + guard + `]}}`, strings.ReplaceAll(reviewed("0"), "HOME", "/work/proj/.codex"), 1},
		{"tracking not reviewed", `{"hooks":{"PreToolUse":[` + guard + `],"Stop":[` + string(c.hooks()[5].json()) + `]}}`, reviewed("0"), 1},
		{"hooks off", `{"hooks":{"PreToolUse":[` + guard + `]}}`, "[features]\nhooks = false\n", 0},
		{"only the user's", `{"hooks":{"Stop":[{"hooks":[]}]}}`, "", 0},
	} {
		home := t.TempDir()
		for name, content := range map[string]string{HooksFile: tt.hooks, "config.toml": tt.config} {
			if content == "" {
				continue
			}
			if err := os.WriteFile(filepath.Join(home, name), []byte(strings.ReplaceAll(content, "HOME", home)), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if got, err := c.HooksToReview(home); err != nil || got != tt.want {
			t.Errorf("%s: %d, %v; want %d", tt.name, got, err, tt.want)
		}
	}
}
