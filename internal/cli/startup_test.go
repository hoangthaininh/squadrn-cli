package cli

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestStartupFiles(t *testing.T) {
	for _, tt := range []struct {
		name, shell, goos string
		have, want        []string
	}{
		{"zsh", "zsh", "linux", []string{".profile"}, []string{".zshrc"}},
		{"bash, Ubuntu", "bash", "linux", []string{".bashrc", ".profile"}, []string{".bashrc", ".profile"}},
		{"bash, Fedora", "bash", "linux", []string{".bashrc", ".bash_profile"}, []string{".bashrc", ".bash_profile"}},
		{"bash reads only the first", "bash", "linux", []string{".bash_login", ".profile"}, []string{".bashrc", ".bash_login"}},
		{"bash, nothing there", "bash", "linux", nil, []string{".bashrc", ".profile"}},
		{"bash, macOS", "bash", "darwin", nil, []string{".bash_profile"}},
		{"bash, macOS, a .profile stays in use", "bash", "darwin", []string{".profile"}, []string{".profile"}},
		{"fish", "fish", "linux", nil, nil},
	} {
		home := t.TempDir()
		for _, f := range tt.have {
			if err := os.WriteFile(filepath.Join(home, f), nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		var got []string
		for _, f := range startupFiles(tt.shell, home, "", tt.goos) {
			got = append(got, filepath.Base(f))
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("%s: %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestReadsRCLast(t *testing.T) {
	for text, want := range map[string]bool{
		"":                       false,
		"PATH=$HOME/bin:$PATH\n": false,
		"if [ -f ~/.bashrc ]; then\n\t. ~/.bashrc\nfi\n":              true,
		"PATH=$HOME/bin:$PATH\n. ~/.bashrc\n":                         true,
		". ~/.bashrc\n# set PATH so it includes the user's own bin\n": true,
		". ~/.bashrc\nPATH=\"$HOME/.local/bin:$PATH\"\n":              false,
		"# . ~/.bashrc\n": false,
	} {
		if got := readsRCLast(text); got != want {
			t.Errorf("%q: %v", text, got)
		}
	}
}
