package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/agent/claude"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// --pick lists this folder's sessions of the account used before, last written first, and
// takes the number typed, Enter giving the first, after a wrong answer is refused.
func TestPickTranscript_ListsAndTakesTheAnswer(t *testing.T) {
	home := t.TempDir()
	cwd := filepath.Join(home, "acme")
	if err := os.MkdirAll(cwd, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(cwd)
	env := map[string]string{"HOME": home}
	getenv := func(k string) string { return env[k] }
	before := profile.Account{Name: "acme-1", Agent: profile.AgentClaude}
	project, _ := claude.ProjectDirName(cwd)
	folder := filepath.Join(agent.Homes{Dirs: xdg.DirsFor(home, getenv)}.Dir(before), "projects", project)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for name, age := range map[string]time.Duration{"old": 3 * time.Hour, "new": time.Minute, "mid": time.Hour} {
		path := filepath.Join(folder, name+".jsonl")
		if err := os.WriteFile(path, []byte("{\"secret\":\"never shown\"}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, now.Add(-age), now.Add(-age)); err != nil {
			t.Fatal(err)
		}
	}
	for _, tt := range []struct {
		answers []string
		want    string
	}{{[]string{"9", "abc", "3"}, "old"}, {[]string{""}, "new"}, {[]string{"2"}, "mid"}} {
		in, stdout, stderr := tempFile(t, "stdin"), tempFile(t, "stdout"), tempFile(t, "stderr")
		if _, err := in.WriteString(strings.Join(tt.answers, "\n") + "\n"); err != nil {
			t.Fatal(err)
		}
		if _, err := in.Seek(0, 0); err != nil {
			t.Fatal(err)
		}
		a := &app{stdin: in, stdout: stdout, stderr: stderr, getenv: getenv, color: "never", isTerminal: func(*os.File) bool { return true }}
		got, err := a.pickTranscript(a.newUseCmd(), agent.Homes{Dirs: xdg.DirsFor(home, getenv)}.Dir(before), before.Name)
		if err != nil {
			t.Fatal(err)
		}
		if filepath.Base(got) != tt.want+".jsonl" {
			t.Errorf("answers %q: picked %s, want %s.jsonl", tt.answers, got, tt.want)
		}
		out := readFile(t, stdout)
		if !strings.Contains(out, "1 KB  new\n") || strings.Index(out, "  new\n") > strings.Index(out, "  mid\n") || strings.Index(out, "  mid\n") > strings.Index(out, "  old\n") || strings.Contains(out, "never shown") {
			t.Errorf("listing:\n%s", out)
		}
		if len(tt.answers) > 1 && !strings.Contains(readFile(t, stderr), "9 is not a number from 1 to 3") {
			t.Errorf("stderr lacks the refusal:\n%s", readFile(t, stderr))
		}
	}
}

func TestSizeText(t *testing.T) {
	for n, want := range map[int64]string{0: "1 KB", 1500: "2 KB", 3 << 20: "3.0 MB"} {
		if got := sizeText(n); got != want {
			t.Errorf("sizeText(%d) = %q, want %q", n, got, want)
		}
	}
}
