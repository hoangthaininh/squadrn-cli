package hook

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/hoangthaininh/squadrn-cli/internal/agent/claude"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// box is the sandbox a gate runs in on Linux: bwrap, which Claude Code's own sandbox needs too.
// Claude can write what the gate runs, so the gate may do no more than a command of Claude's in
// that sandbox (ADR 0090).
type box struct {
	home     string
	accounts string // the folder with squadrn's accounts
	cache    string // where the gate keeps a cache, apart from the user's own
}

// secretPlaces hold sign-ins and keys, by their path in home: the list Claude Code hides from its
// sandboxed commands (Claude Code docs, Sandbox reference, "Credentials hidden by default"), and the
// sockets in home that lead out of a sandbox.
var secretPlaces = []string{
	".ssh", ".aws", ".config/gcloud", ".azure", ".okta", ".vault-token", ".terraform.d/credentials.tfrc.json", ".terraformrc", ".gnupg",
	".claude", ".codex",
	".1password", ".docker/run", ".docker/desktop", ".colima", ".lima", ".rd",
}

// socketVars name a socket of the machine, wherever it is.
var socketVars = []string{"SSH_AUTH_SOCK", "DOCKER_HOST"}

// runProtected are the names in a project that other programs run things from: Git hooks, and the
// hooks, servers and tasks of Claude Code and editors. Those marked are held back also when missing.
var runProtected = []struct {
	name    string
	missing bool
}{{".git", true}, {".claude", true}, {".mcp.json", false}, {".vscode", false}, {".idea", false}}

// command wraps argv, run in dir, for bwrap. done takes away what had to be made for it, and reports
// whether the box ran argv at all.
func (b box) command(ctx context.Context, argv []string, dir string, getenv func(string) string) (cmd *exec.Cmd, done func() bool, err error) {
	bwrap, err := exec.LookPath("bwrap")
	if err != nil {
		return nil, nil, err
	}
	if err := os.MkdirAll(b.cache, 0o700); err != nil {
		return nil, nil, err
	}
	dir = canonical(dir)
	root := projectRoot(dir, b.home)
	args := []string{
		"--die-with-parent", "--unshare-user", "--unshare-net", "--unshare-pid", "--unshare-ipc", "--new-session",
		"--ro-bind", "/", "/", "--dev", "/dev", "--proc", "/proc",
		"--tmpfs", "/tmp", "--tmpfs", "/run", "--ro-bind-try", "/run/current-system", "/run/current-system", // the programs of NixOS
	}
	inside := func(path string) bool { return root != "" && xdg.Contains(root, path) }
	var after []string // in the project, so hidden once that is there
	for _, place := range b.hidden(getenv) {
		info, err := os.Stat(place)
		if err != nil {
			continue
		}
		hide := []string{"--ro-bind", "/dev/null", place}
		if info.IsDir() {
			hide = []string{"--tmpfs", place}
		}
		if inside(place) {
			after = append(after, hide...)
		} else {
			args = append(args, hide...)
		}
	}
	args = append(args, "--bind", b.cache, b.cache)
	var made []string
	if root == "" {
		args = append(args, "--ro-bind", dir, dir)
	} else {
		args = append(args, "--bind", root, root)
		for _, p := range runProtected {
			path := filepath.Join(root, p.name)
			if _, err := os.Lstat(path); err == nil {
				args = append(args, "--ro-bind-try", path, path)
				continue
			}
			if p.missing && os.Mkdir(path, 0o700) == nil {
				made = append(made, path)
				args = append(args, "--tmpfs", path, "--remount-ro", path)
			}
		}
	}
	args = append(append(args, after...), "--setenv", "TMPDIR", "/tmp", "--setenv", "XDG_CACHE_HOME", b.cache)
	for _, name := range claude.SecretVars() {
		args = append(args, "--unsetenv", name)
	}
	read, write, err := os.Pipe()
	if err != nil {
		removeAll(made)
		return nil, nil, err
	}
	args = append(append(args, "--chdir", dir, "--json-status-fd", "3", "--"), argv...)
	cmd = exec.CommandContext(ctx, bwrap, args...) //nolint:gosec // the gate command of the user's profile
	cmd.ExtraFiles = []*os.File{write}
	return cmd, func() bool {
		removeAll(made)
		_ = write.Close()
		defer func() { _ = read.Close() }()
		status, _ := io.ReadAll(io.LimitReader(read, 4<<10)) // two short lines; the exit code comes only from a command that ran
		return bytes.Contains(status, []byte(`"exit-code"`))
	}, nil
}

// hidden are the places the gate must not reach, with links resolved, as bwrap needs them.
func (b box) hidden(getenv func(string) string) []string {
	places := []string{b.accounts}
	for _, p := range secretPlaces {
		places = append(places, filepath.Join(b.home, p))
	}
	for _, name := range socketVars {
		if path := strings.TrimPrefix(getenv(name), "unix://"); filepath.IsAbs(path) {
			places = append(places, path)
		}
	}
	var out []string
	for _, p := range places {
		resolved, err := filepath.EvalSymlinks(p)
		if err != nil || xdg.Contains("/tmp", resolved) || xdg.Contains("/run", resolved) { // missing, or hidden with its folder
			continue
		}
		out = append(out, resolved)
	}
	return out
}

// projectRoot is the folder a gate in dir may write in: that of the repository, or dir outside one.
// It is "" for home and what holds it, where the user's own files are.
func projectRoot(dir, home string) string {
	root := dir
	for d := dir; ; d = filepath.Dir(d) {
		if _, err := os.Lstat(filepath.Join(d, ".git")); err == nil {
			if !xdg.Contains(d, home) {
				root = d
			}
			break
		}
		if d == filepath.Dir(d) {
			break
		}
	}
	if xdg.Contains(root, home) {
		return ""
	}
	return root
}

// removeAll removes the empty folders a run was given; one that got something in it meanwhile stays.
func removeAll(dirs []string) {
	for _, d := range dirs {
		_ = os.Remove(d)
	}
}

func canonical(path string) string {
	if resolved, err := xdg.Canonical(path); err == nil {
		return resolved
	}
	return path
}
