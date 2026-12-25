package claude

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
)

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

// userNamespaceLimit is 1 where AppArmor keeps programs from using user namespaces, as Ubuntu
// does; tests replace it.
var userNamespaceLimit = "/proc/sys/kernel/apparmor_restrict_unprivileged_userns"

// Where to read what to do about a sandbox that does not start: Claude Code's docs, or under
// Ubuntu's restriction squadrn's, since the fix of the former does not hold on 26.04.
const (
	sandboxHelp         = "https://code.claude.com/docs/en/sandbox-troubleshooting#commands-run-unsandboxed"
	sandboxAppArmorHelp = "https://github.com/hoangthaininh/squadrn-cli/blob/main/docs/troubleshooting.md#dependencysandbox_blocked"
)

// SandboxBlocked tries what Claude Code's Linux sandbox does before it runs a command: bwrap
// makes a user namespace, and its seccomp helper one more inside it. Ubuntu's own AppArmor
// profile allows the first and refuses the second, so bwrap alone looks fine there while every
// command fails (ADR 0074). It reports whether the system refuses, and the docs page for it;
// nothing is written, and the trial has no network. find returns the path of a program.
func SandboxBlocked(ctx context.Context, find func(string) (string, bool)) (blocked bool, help string) {
	bwrap, ok := find("bwrap")
	if !ok {
		return false, "" // MissingSandbox says so
	}
	nothing, ok := find("true")
	if !ok {
		return false, "" // no program to try with, as harmless as it is
	}
	args := []string{
		"--ro-bind", "/", "/", "--dev", "/dev", "--proc", "/proc",
		"--unshare-user", "--unshare-pid", "--unshare-net", "--",
	}
	if unshare, ok := find("unshare"); ok {
		args = append(args, unshare, "--user", "--map-root-user")
	}
	err := agent.RunGroup(ctx, bwrap, append(args, nothing), func(cmd *exec.Cmd) {
		cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
	})
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return false, "" // it works, or the trial itself could not run
	}
	if limit, err := os.ReadFile(userNamespaceLimit); err == nil && string(bytes.TrimSpace(limit)) == "1" {
		return true, sandboxAppArmorHelp
	}
	return true, sandboxHelp
}
