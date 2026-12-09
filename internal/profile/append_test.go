package profile

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

const newAccount = `[account.globex-codex]  # added by sqd account add
agent = "codex"
auth  = "subscription"
`

func copySample(t *testing.T, mode os.FileMode) (string, []byte) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	data, err := os.ReadFile(filepath.Join("testdata", "sample.toml"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "squadrn.toml")
	if err := os.WriteFile(path, data, mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	return path, data
}

func TestAppendTable_KeepsEveryByteAndAddsTheTable(t *testing.T) {
	path, old := copySample(t, 0o600)
	if err := AppendTable(path, newAccount, os.Getenv); err != nil {
		t.Fatalf("AppendTable() = %v, problems %+v", err, problemsOrNil(err))
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := append(append(bytes.Clone(old), '\n'), newAccount...)
	if !bytes.Equal(got, want) {
		t.Fatalf("file =\n%s\nwant\n%s", got, want)
	}
	p, err := Load(path, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if p.Accounts["globex-codex"].Agent != AgentCodex {
		t.Errorf("appended account = %+v", p.Accounts["globex-codex"])
	}
}

func TestAppended_SeparatesWithOneBlankLine(t *testing.T) {
	tests := []struct{ old, table, want string }{
		{"a = 1", "[t]", "a = 1\n\n[t]\n"},
		{"a = 1\n", "[t]\n", "a = 1\n\n[t]\n"},
		{"a = 1\n\n", "\n\n[t]\n", "a = 1\n\n[t]\n"},
		{"# only a comment\n", "[t]", "# only a comment\n\n[t]\n"},
		{"", "[t]", "[t]\n"},
	}
	for _, tt := range tests {
		if got := string(appended([]byte(tt.old), tt.table)); got != tt.want {
			t.Errorf("appended(%q, %q) = %q, want %q", tt.old, tt.table, got, tt.want)
		}
	}
}

func TestAppendTable_InvalidResultLeavesFileUntouched(t *testing.T) {
	path, old := copySample(t, 0o640)
	for _, table := range []string{
		"[account.acme-claude]\nagent = \"claude\"\n", // already defined
		"[account.bad-codex]\nagent = \"gemini\"\n",   // breaks a rule
		"[workspace.zz]\ndir = \"~/work/acme\"\n",     // same directory as acme
		"[account.leak-codex]\nagent = \"codex\"\nauth = \"api-key\"\nsecret = \"sk-1\"\n",
	} {
		err := AppendTable(path, table, os.Getenv)
		if len(problemsOf(t, err)) == 0 {
			t.Errorf("AppendTable(%q) reported no problem", table)
		}
		got, rerr := os.ReadFile(path)
		if rerr != nil {
			t.Fatal(rerr)
		}
		if !bytes.Equal(got, old) {
			t.Fatalf("AppendTable(%q) changed the file", table)
		}
	}
	assertMode(t, path, 0o640)
}

func TestAppendTable_KeepsFileMode(t *testing.T) {
	path, _ := copySample(t, 0o640)
	if err := AppendTable(path, newAccount, os.Getenv); err != nil {
		t.Fatal(err)
	}
	assertMode(t, path, 0o640)
}

func assertMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != want {
		t.Errorf("mode = %v, want %v", fi.Mode().Perm(), want)
	}
}

func TestAppendTable_WritesThroughSymlink(t *testing.T) {
	target, old := copySample(t, 0o600)
	link := filepath.Join(t.TempDir(), "squadrn.toml")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if err := AppendTable(link, newAccount, os.Getenv); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Lstat(link)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode()&os.ModeSymlink == 0 {
		t.Fatal("the link was replaced by a regular file")
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(got, old) || len(got) == len(old) {
		t.Fatal("the target did not get the table")
	}
}

func TestAppendTable_FileSavedMeanwhileIsFileChanged(t *testing.T) {
	path, _ := copySample(t, 0o600)
	edited := []byte("schema = 1\n# saved by an editor\n")
	afterValidate = func() {
		if err := os.WriteFile(path, edited, 0o600); err != nil {
			t.Error(err)
		}
	}
	t.Cleanup(func() { afterValidate = func() {} })
	err := AppendTable(path, newAccount, os.Getenv)
	if errorCode(err) != "state.file_changed" {
		t.Fatalf("AppendTable() = %v, want state.file_changed", err)
	}
	got, _ := os.ReadFile(path)
	if !bytes.Equal(got, edited) {
		t.Fatal("the editor's content was overwritten")
	}
}

func TestAppendTable_MissingFileIsProfileNotFound(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	err := AppendTable(filepath.Join(t.TempDir(), "squadrn.toml"), newAccount, os.Getenv)
	if errorCode(err) != "profile.not_found" {
		t.Fatalf("AppendTable() = %v, want profile.not_found", err)
	}
}

func TestAppendTable_RelativeHomeIsNoHome(t *testing.T) {
	path, _ := copySample(t, 0o600)
	t.Setenv("HOME", "relative")
	if err := AppendTable(path, newAccount, os.Getenv); errorCode(err) != "state.no_home" {
		t.Fatalf("AppendTable() = %v, want state.no_home", err)
	}
}

func TestAppendTable_UnreadableFileIsIOFailed(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads any file")
	}
	path, _ := copySample(t, 0o600)
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	if err := AppendTable(path, newAccount, os.Getenv); errorCode(err) != "state.io_failed" {
		t.Fatalf("AppendTable() = %v, want state.io_failed", err)
	}
}
