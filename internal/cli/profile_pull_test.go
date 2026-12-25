package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// On a terminal, approving new commits goes on to sync, whose plan and question follow; a no
// there keeps the approval and says what is left (ADR 0070).
func TestProfilePull_GoesOnToSync(t *testing.T) {
	const account = "[account.%s]\nagent = \"claude\"\nauth = \"subscription\"\n"
	for _, tt := range []struct {
		name, answer    string
		applied         bool
		want, wantNever string
	}{
		{"yes", "y", true, "Applied ", "Next: sqd sync"},
		{"no", "n", false, "Next: sqd sync", "Applied "},
	} {
		t.Run(tt.name, func(t *testing.T) {
			env := newMachine(t, filepath.Join(t.TempDir(), "work"))
			for _, k := range []string{"GIT_AUTHOR_NAME", "GIT_COMMITTER_NAME"} {
				t.Setenv(k, "Owner")
			}
			for _, k := range []string{"GIT_AUTHOR_EMAIL", "GIT_COMMITTER_EMAIL"} {
				t.Setenv(k, "owner@acme.com")
			}
			remote := t.TempDir()
			git := func(args ...string) {
				t.Helper()
				if out, err := exec.Command("git", append([]string{"-C", remote}, args...)...).CombinedOutput(); err != nil {
					t.Fatalf("git %v: %v\n%s", args, err, out)
				}
			}
			commit := func(accounts ...string) {
				t.Helper()
				toml := "schema = 1\n"
				for _, name := range accounts {
					toml += strings.Replace(account, "%s", name, 1)
				}
				if err := os.WriteFile(filepath.Join(remote, "squadrn.toml"), []byte(toml), 0o600); err != nil {
					t.Fatal(err)
				}
				git("add", ".")
				git("commit", "-q", "-m", "accounts")
			}
			git("init", "-q")
			commit("first")
			onTerminal(t, env, nil, "init", "--profile", "file://"+remote, "--yes")
			onTerminal(t, env, nil, "sync", "--yes")
			commit("first", "second")
			out, errOut := onTerminal(t, env, []string{"y", tt.answer}, "profile", "pull")
			if !strings.Contains(out, "now the trusted commit.") || !strings.Contains(out, tt.want) || strings.Contains(out, tt.wantNever) {
				t.Errorf("stdout:\n%s", out)
			}
			if n := strings.Count(errOut, "[y/N]"); n != 2 {
				t.Errorf("%d questions, want 2:\n%s", n, errOut)
			}
			_, err := os.Stat(filepath.Join(env["HOME"], ".local/share/squadrn/accounts/claude/second/settings.json"))
			if (err == nil) != tt.applied {
				t.Errorf("the new account's settings: %v, want applied %v", err, tt.applied)
			}
		})
	}
}
