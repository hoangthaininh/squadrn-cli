package profile

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

const commented = `# my profile: comments and spacing stay as written
schema = 1   # schema

[account.me-codex]   # personal
agent = "codex"
auth  = "subscription"
`

func writeProfile(t *testing.T, content string, mode os.FileMode) string {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	path := filepath.Join(t.TempDir(), "squadrn.toml")
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	return path
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestAppendTable_KeepsEveryByteBefore(t *testing.T) {
	path := writeProfile(t, commented, 0o600)

	err := AppendTable(path, "\n[workspace.home]\ndir = \"~/code\"\ncodex = \"me-codex\"\n\n")
	if err != nil {
		t.Fatal(err)
	}

	want := commented + "\n[workspace.home]\ndir = \"~/code\"\ncodex = \"me-codex\"\n"
	if got := read(t, path); got != want {
		t.Fatalf("file =\n%s\nwant\n%s", got, want)
	}
}

func TestAppendTable_Separator(t *testing.T) {
	const table = "[defaults]\nsecret_backend = \"env\""
	tests := []struct{ name, old, want string }{
		{"no final newline", "schema = 1", "schema = 1\n\n" + table + "\n"},
		{"one final newline", "schema = 1\n", "schema = 1\n\n" + table + "\n"},
		{"blank line already", "schema = 1\n\n", "schema = 1\n\n" + table + "\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(appended([]byte(tt.old), table)); got != tt.want {
				t.Fatalf("appended = %q, want %q", got, tt.want)
			}
		})
	}
	if got := string(appended(nil, table)); got != table+"\n" {
		t.Fatalf("appended to empty = %q", got)
	}
}

func TestAppendTable_InvalidResultLeavesTheFileUntouched(t *testing.T) {
	path := writeProfile(t, commented, 0o600)

	err := AppendTable(path, "[workspace.home]\ndir = \"~/code\"\nclaude = \"nobody\"\n")

	var ve *ValidationError
	if !errors.As(err, &ve) || len(ve.Problems) != 1 || ve.Problems[0].Path != "workspace.home.claude" {
		t.Fatalf("err = %v, want one problem at workspace.home.claude", err)
	}
	if got := read(t, path); got != commented {
		t.Fatalf("file changed:\n%s", got)
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Fatalf("directory holds %d entries, want only the profile", len(entries))
	}
}

func TestAppendTable_KeepsTheMode(t *testing.T) {
	path := writeProfile(t, commented, 0o640)

	if err := AppendTable(path, "[defaults]\nsecret_backend = \"env\"\n"); err != nil {
		t.Fatal(err)
	}

	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o640 {
		t.Fatalf("mode = %v, want 0640", fi.Mode().Perm())
	}
}

// A profile kept in a dotfiles repository and linked into place stays a link, and the
// repository's copy gets the table.
func TestAppendTable_WritesThroughASymlink(t *testing.T) {
	target := writeProfile(t, commented, 0o600)
	link := filepath.Join(t.TempDir(), "squadrn.toml")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}

	if err := AppendTable(link, "[defaults]\nsecret_backend = \"env\"\n"); err != nil {
		t.Fatal(err)
	}

	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("link replaced: %v, %v", fi, err)
	}
	if got := read(t, target); got != commented+"\n[defaults]\nsecret_backend = \"env\"\n" {
		t.Fatalf("target =\n%s", got)
	}
}

// A save by someone else while the table is checked is not overwritten.
func TestAppendTable_FileSavedMeanwhileIsFileChanged(t *testing.T) {
	path := writeProfile(t, commented, 0o600)
	saved := commented + "# saved by the user\n"
	afterValidate = func() {
		if err := os.WriteFile(path, []byte(saved), 0o600); err != nil {
			t.Error(err)
		}
	}
	t.Cleanup(func() { afterValidate = func() {} })

	err := AppendTable(path, "[defaults]\nsecret_backend = \"env\"\n")

	if code := codeOf(err); code != "state.file_changed" {
		t.Fatalf("code = %q (%v)", code, err)
	}
	if got := read(t, path); got != saved {
		t.Fatalf("file =\n%s", got)
	}
}

func TestAppendTable_MissingFileIsProfileNotFound(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	err := AppendTable(filepath.Join(t.TempDir(), "squadrn.toml"), "[defaults]\n")

	if code := codeOf(err); code != "profile.not_found" {
		t.Fatalf("code = %q (%v)", code, err)
	}
}

func TestAppendTable_UnreadableFileIsIOFailed(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	err := AppendTable(t.TempDir(), "[defaults]\n") // a directory

	if code := codeOf(err); code != "state.io_failed" {
		t.Fatalf("code = %q (%v)", code, err)
	}
}

func TestAppendTable_RelativeHomeIsNoHome(t *testing.T) {
	path := writeProfile(t, commented, 0o600)
	t.Setenv("HOME", "relative")

	if code := codeOf(AppendTable(path, "[defaults]\n")); code != "state.no_home" {
		t.Fatalf("code = %q", code)
	}
}

func codeOf(err error) string {
	var e *msg.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}
