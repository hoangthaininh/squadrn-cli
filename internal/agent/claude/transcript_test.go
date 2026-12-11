package claude

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestProjectDirName_ReplacesEveryNonAlphanumeric(t *testing.T) {
	tests := []struct{ dir, want string }{
		{"/Users/me/work/acme", "-Users-me-work-acme"},
		{"/home/me/my_project.v2", "-home-me-my-project-v2"},
		{"/home/me/dự án", "-home-me-d---n"},
		{"/home/me/🙂x", "-home-me---x"}, // two UTF-16 code units
		{"/" + strings.Repeat("a", 199), "-" + strings.Repeat("a", 199)},
	}
	for _, tt := range tests {
		if got, ok := ProjectDirName(tt.dir); !ok || got != tt.want {
			t.Errorf("ProjectDirName(%q) = %q, %v; want %q", tt.dir, got, ok, tt.want)
		}
	}
	if _, ok := ProjectDirName("/" + strings.Repeat("a", 200)); ok {
		t.Error("a name over 200 characters is derived; Claude Code hashes it")
	}
}

func TestNewestTranscript_PicksLatestModified(t *testing.T) {
	config := t.TempDir()
	dir := "/home/me/acme"
	folder := filepath.Join(config, "projects", "-home-me-acme")
	if err := os.MkdirAll(filepath.Join(folder, "sub.jsonl"), 0o700); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	write := func(name string, age time.Duration) {
		path := filepath.Join(folder, name)
		if err := os.WriteFile(path, []byte("{}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, now.Add(-age), now.Add(-age)); err != nil {
			t.Fatal(err)
		}
	}

	if _, ok, err := NewestTranscript(config, dir, ""); ok || err != nil {
		t.Fatalf("empty folder: ok %v, err %v", ok, err)
	}
	write("aaa.jsonl", time.Hour)
	write("ccc.jsonl", time.Minute)
	write("bbb.jsonl", 2*time.Hour)
	write("notes.txt", 0)
	got, ok, err := NewestTranscript(config, dir, "")
	if err != nil || !ok || got != filepath.Join(folder, "ccc.jsonl") {
		t.Fatalf("NewestTranscript = %q, %v, %v; want ccc.jsonl", got, ok, err)
	}
	if _, ok, _ := NewestTranscript(config, "/home/me/other", ""); ok {
		t.Error("found a transcript of another folder")
	}
	if _, ok, _ := NewestTranscript(t.TempDir(), dir, ""); ok {
		t.Error("found a transcript without a projects folder")
	}
	named := filepath.Join(config, "projects", "mine")
	if err := os.MkdirAll(named, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(named, "x.jsonl"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got, ok, _ := NewestTranscript(config, dir, "mine"); !ok || got != filepath.Join(named, "x.jsonl") {
		t.Errorf("CLAUDE_CODE_PROJECT_DIR_NAME is not followed: %q", got)
	}
	if got, _, _ := NewestTranscript(config, dir, "../x"); got != filepath.Join(folder, "ccc.jsonl") {
		t.Errorf("a project name with a slash is used: %q", got)
	}
}
