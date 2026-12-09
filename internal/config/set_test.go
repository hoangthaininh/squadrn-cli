package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSet_KeepsTheRestOfTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	before := "# my settings\nprofile_dir = \"~/old\"\n\n[gate]\ndefault_timeout = \"90s\" # mine\n"
	if err := os.WriteFile(path, []byte(before), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Set(path, Key{"profile_dir", "/p"}, Key{"trusted_commit", "abc"}); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	want := "# my settings\nprofile_dir = \"/p\"\n\ntrusted_commit = \"abc\"\n\n[gate]\ndefault_timeout = \"90s\" # mine\n"
	if string(got) != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	c, err := Load(path, "/home/u")
	if err != nil || c.TrustedCommit != "abc" || c.ProfileDir != "/p" {
		t.Errorf("Load = %+v, %v", c, err)
	}
}

func TestSet_NewFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	if err := Set(path, Key{"trusted_commit", "abc"}); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	if string(got) != "trusted_commit = \"abc\"\n" {
		t.Errorf("got %q", got)
	}
}
