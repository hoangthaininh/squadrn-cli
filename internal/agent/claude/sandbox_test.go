package claude

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestMissingSandbox_InstallsWithTheMachinesManager(t *testing.T) {
	cases := []struct {
		have     []string
		programs []string
		install  string
	}{
		{[]string{"apt-get", "dnf"}, []string{"bwrap", "socat"}, "sudo apt-get install bubblewrap socat"},
		{[]string{"dnf", "socat"}, []string{"bwrap"}, "sudo dnf install bubblewrap"},
		{[]string{"pacman", "bwrap"}, []string{"socat"}, "sudo pacman -S socat"},
		{[]string{"apk"}, []string{"bwrap", "socat"}, "sudo apk add bubblewrap socat"},
		{nil, []string{"bwrap", "socat"}, ""},
		{[]string{"bwrap", "socat", "apt-get"}, nil, ""},
	}
	for _, c := range cases {
		programs, install := MissingSandbox(func(p string) bool { return slices.Contains(c.have, p) })
		if !slices.Equal(programs, c.programs) || install != c.install {
			t.Errorf("have %v: got %v, %q; want %v, %q", c.have, programs, install, c.programs, c.install)
		}
	}
}

// bwrap can start while the system still refuses the namespace Claude Code's helper makes
// inside it, so the trial makes one too.
func TestSandboxBlocked(t *testing.T) {
	dir := t.TempDir()
	script := func(name, body string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil { //nolint:gosec // a stand-in
			t.Fatal(err)
		}
		return path
	}
	// Runs what follows "--", as bwrap does.
	runs := script("bwrap", `while [ "$1" != -- ]; do shift; done; shift; exec "$@"`)
	refuses := script("bwrap-refused", "echo 'setting up uid map: Permission denied' >&2; exit 1")
	nestedOK, nestedNo := script("unshare", `shift 2; exec "$@"`), script("unshare-refused", "exit 1")
	nothing := script("true", "exit 0") // not always in /bin: macOS and NixOS have it elsewhere
	limit := filepath.Join(dir, "limit")
	old := userNamespaceLimit
	userNamespaceLimit = limit
	t.Cleanup(func() { userNamespaceLimit = old })
	for _, tt := range []struct {
		name, bwrap, unshare, limit string
		blocked                     bool
		help                        string
	}{
		{"works", runs, nestedOK, "1", false, ""},
		{"the nested namespace is refused", runs, nestedNo, "1", true, sandboxAppArmorHelp},
		{"refused, not by AppArmor", runs, nestedNo, "0", true, sandboxHelp},
		{"bwrap itself is refused", refuses, nestedOK, "0", true, sandboxHelp},
		{"no unshare to try with", runs, "", "1", false, ""},
		{"no bwrap", "", nestedOK, "1", false, ""},
		{"bwrap cannot be run", filepath.Join(dir, "gone"), nestedOK, "1", false, ""},
	} {
		if err := os.WriteFile(limit, []byte(tt.limit+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		blocked, help := SandboxBlocked(t.Context(), func(name string) (string, bool) {
			path := map[string]string{"bwrap": tt.bwrap, "unshare": tt.unshare, "true": nothing}[name]
			return path, path != ""
		})
		if blocked != tt.blocked || help != tt.help {
			t.Errorf("%s: %v, %q; want %v, %q", tt.name, blocked, help, tt.blocked, tt.help)
		}
	}
}
