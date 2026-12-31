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

// A value with characters strconv.Quote would escape as \x or \a is still valid TOML, and
// reads back as written.
func TestSet_WritesValidTOMLStrings(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	dir := "/p/café \"q\" \\ \a\x01\x7f\ttab"
	if err := Set(path, Key{"profile_dir", dir}); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	want := `profile_dir = "/p/café \"q\" \\ \u0007\u0001\u007f\ttab"` + "\n"
	if string(got) != want {
		t.Errorf("got %q, want %q", got, want)
	}
	c, err := Load(path, "/home/u")
	if err != nil || c.ProfileDir != dir {
		t.Errorf("Load = %+v, %v", c, err)
	}
}

func TestSetAdoptClaude(t *testing.T) {
	tests := []struct{ name, before, account, want string }{
		{"new file", "", "personal", "[adopt]\nclaude = \"personal\"\n"},
		{"after other keys", "profile_dir = \"/p\"\n\n[gate]\ndefault_timeout = \"90s\" # mine\n", "personal",
			"profile_dir = \"/p\"\n\n[gate]\ndefault_timeout = \"90s\" # mine\n\n[adopt]\nclaude = \"personal\"\n"},
		{"another account", "[adopt]\nclaude = \"old\"\n\n[gate]\ndefault_timeout = \"90s\"\n", "new",
			"[adopt]\nclaude = \"new\"\n\n[gate]\ndefault_timeout = \"90s\"\n"},
		{"header at the end", "[adopt]", "new", "[adopt]\nclaude = \"new\"\n"},
		{"undo", "profile_dir = \"/p\"\n\n[adopt]\nclaude = \"old\"\n\n[gate]\ndefault_timeout = \"90s\"\n", "",
			"profile_dir = \"/p\"\n\n[gate]\ndefault_timeout = \"90s\"\n"},
		{"undo keeps a comment", "[adopt]\n# mine\nclaude = \"old\"\n", "", "[adopt]\n# mine\n"},
		{"undo at the end", "profile_dir = \"/p\"\n\n[adopt]\nclaude = \"old\"\n", "", "profile_dir = \"/p\"\n"},
		{"undo of nothing", "profile_dir = \"/p\"\n", "", "profile_dir = \"/p\"\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), FileName)
			if err := os.WriteFile(path, []byte(tt.before), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := SetAdoptClaude(path, "/home/u", tt.account); err != nil {
				t.Fatal(err)
			}
			if got, _ := os.ReadFile(path); string(got) != tt.want {
				t.Errorf("got\n%s\nwant\n%s", got, tt.want)
			}
			if c, err := Load(path, "/home/u"); err != nil || c.AdoptClaude != tt.account {
				t.Errorf("Load = %+v, %v", c, err)
			}
		})
	}
}

// The key in a TOML form the writer does not know: the file stays, and the error says to edit it.
func TestSetAdoptClaude_LeavesOtherForms(t *testing.T) {
	for _, before := range []string{"adopt.claude = \"old\"\n", "adopt = { claude = \"old\" }\n", "[adopt]\n\"claude\" = \"old\"\n"} {
		path := filepath.Join(t.TempDir(), FileName)
		if err := os.WriteFile(path, []byte(before), 0o600); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"", "new"} {
			if err := SetAdoptClaude(path, "/home/u", name); err == nil {
				t.Errorf("%q to %q: no error", before, name)
			}
			if got, _ := os.ReadFile(path); string(got) != before {
				t.Errorf("%q became %q", before, got)
			}
		}
	}
}
