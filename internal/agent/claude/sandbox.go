package claude

import "strings"

// sandboxPackages maps each program Claude Code's Linux sandbox runs to the package that
// installs it on every distribution squadrn knows (Sandboxing, Prerequisites).
var sandboxPackages = []struct{ program, pkg string }{
	{"bwrap", "bubblewrap"},
	{"socat", "socat"},
}

// packageManagers are the install commands of the Linux package managers, in the order they
// are looked for: a distribution may ship more than one, and the first is the native one.
var packageManagers = []struct{ program, install string }{
	{"apt-get", "sudo apt-get install"},
	{"dnf", "sudo dnf install"},
	{"zypper", "sudo zypper install"},
	{"pacman", "sudo pacman -S"},
	{"apk", "sudo apk add"},
}

// MissingSandbox returns the programs of the Linux sandbox that are not installed, and the
// command that installs their packages with the machine's package manager, or "" when none
// is found. has reports whether a program is on PATH.
func MissingSandbox(has func(string) bool) (programs []string, install string) {
	var pkgs []string
	for _, s := range sandboxPackages {
		if !has(s.program) {
			programs = append(programs, s.program)
			pkgs = append(pkgs, s.pkg)
		}
	}
	if len(programs) == 0 {
		return nil, ""
	}
	for _, m := range packageManagers {
		if has(m.program) {
			return programs, m.install + " " + strings.Join(pkgs, " ")
		}
	}
	return programs, ""
}
