package claude

import (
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
