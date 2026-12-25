package agent

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"
)

// Apply returns environ, a list of "NAME=value" entries, with vars applied: a set variable
// replaces every entry of that name, an unset one removes them, and a List variable puts its
// value first in the existing path list without repeating it. Other entries keep their
// order; set variables follow them in the order of vars.
func Apply(environ []string, vars []EnvVar) []string {
	current := map[string]string{}
	touched := map[string]bool{}
	for _, v := range vars {
		touched[v.Name] = true
	}
	out := make([]string, 0, len(environ)+len(vars))
	for _, kv := range environ {
		name, value, _ := strings.Cut(kv, "=")
		if touched[name] {
			current[name] = value
			continue
		}
		out = append(out, kv)
	}
	for _, v := range vars {
		if v.Value == nil {
			continue
		}
		value := *v.Value
		if v.List {
			value = prependList(value, current[v.Name], v.Stale)
		}
		out = append(out, v.Name+"="+value)
	}
	return out
}

// prependList puts first before the entries of list, dropping empty entries, copies and
// entries inside the folder stale, when it is set.
func prependList(first, list, stale string) string {
	entries := []string{first}
	for _, e := range strings.Split(list, ":") {
		if stale != "" && strings.HasPrefix(filepath.Clean(e), stale+string(filepath.Separator)) {
			continue
		}
		if e != "" && !slices.Contains(entries, e) {
			entries = append(entries, e)
		}
	}
	return strings.Join(entries, ":")
}

// ErrNotInstalled means the agent's binary is not on PATH.
var ErrNotInstalled = errors.New("agent is not installed")

// ErrUnknownVersion means the agent's --version output names no version.
var ErrUnknownVersion = errors.New("agent version is unreadable")

// ExitError is an agent command that exited with a status other than the ones its caller
// expects.
type ExitError struct {
	Name string
	Code int
}

func (e *ExitError) Error() string { return e.Name + " exited with an unexpected status" }

// maxProbe caps what Probe keeps of a command's stdout.
const maxProbe = 1 << 20

// probeTimeout bounds a command that only reports; tests shorten it.
var probeTimeout = 10 * time.Second

// versionRE takes the whole version token, pre-release suffix included, so that
// compat.ParseVersion can reject "0.174.0-alpha.2" instead of seeing "0.174.0".
var versionRE = regexp.MustCompile(`\b(\d+\.\d+\.\d+\S*)`)

// Locate returns the agent's real binary through h.Find, or ErrNotInstalled.
func (h Host) Locate(name string) (string, error) {
	if h.Find == nil {
		return "", ErrNotInstalled
	}
	path, err := h.Find(name)
	if err != nil || path == "" {
		return "", ErrNotInstalled
	}
	return path, nil
}

// Detect finds the agent and reads its version from "<binary> --version", without the
// account's variables and without opening a session.
func (h Host) Detect(ctx context.Context, name string) (Install, error) {
	path, err := h.Locate(name)
	if err != nil {
		return Install{}, err
	}
	out, code, err := h.Probe(ctx, path, []string{"--version"}, nil)
	if err != nil {
		return Install{Path: path}, err
	}
	first, _, _ := strings.Cut(string(out), "\n")
	m := versionRE.FindStringSubmatch(first)
	if code != 0 || m == nil {
		return Install{Path: path}, ErrUnknownVersion
	}
	return Install{Path: path, Version: m[1]}, nil
}

// Probe runs a command that only reports, such as --version or a status: stdin empty,
// stderr discarded, stdout read up to 1 MiB, ten seconds at most. It returns stdout and
// the exit status; a status is not an error.
func (h Host) Probe(ctx context.Context, path string, args []string, vars []EnvVar) ([]byte, int, error) {
	return h.probe(ctx, path, args, vars, false)
}

// ProbeStderr is Probe for a command that reports on stderr, as codex login status does;
// stdout is discarded instead. What it returns is for parsing, never for printing.
func (h Host) ProbeStderr(ctx context.Context, path string, args []string, vars []EnvVar) ([]byte, int, error) {
	return h.probe(ctx, path, args, vars, true)
}

func (h Host) probe(ctx context.Context, path string, args []string, vars []EnvVar, stderr bool) ([]byte, int, error) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	var out limitedBuffer
	err := RunGroup(ctx, path, args, func(cmd *exec.Cmd) {
		cmd.Env = Apply(h.Environ, vars)
		if stderr {
			cmd.Stderr = &out
		} else {
			cmd.Stdout = &out
		}
	})
	if ctx.Err() != nil {
		return nil, 0, ctx.Err()
	}
	if errors.Is(err, context.Canceled) {
		return nil, 0, err
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() >= 0 {
		return out.Bytes(), exit.ExitCode(), nil
	}
	if err != nil {
		return nil, 0, err
	}
	return out.Bytes(), 0, nil
}

// RunGroup runs path to its end in a process group of its own, set up by setup. When ctx
// ends, the whole group is killed, so a helper the program started cannot outlive it (spec
// "Tiến trình con và tín hiệu"). Out of the terminal's foreground group, the program misses
// the terminal's Ctrl-C; RunGroup kills the group on an interrupt instead, then raises it
// again in squadrn, which ends as it would have. It returns context.Canceled then.
func RunGroup(ctx context.Context, path string, args []string, setup func(*exec.Cmd)) error {
	interrupted, stop := signal.NotifyContext(ctx, os.Interrupt)
	defer stop()
	cmd := exec.CommandContext(interrupted, path, args...) //nolint:gosec // an agent, git or squadrn itself
	setup(cmd)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second // a grandchild that left the group may hold the pipe open
	err := cmd.Run()
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case interrupted.Err() != nil:
		// Other probes may still hold a handler; Reset gives the signal back its default
		// action for all of them, so the one raised here ends squadrn.
		signal.Reset(os.Interrupt)
		_ = syscall.Kill(os.Getpid(), syscall.SIGINT)
		return context.Canceled
	case errors.Is(err, exec.ErrWaitDelay):
		// The program ended well and what it printed is read; only its output stayed open, held
		// by a process it left behind or, on a busy machine, by one squadrn is just starting.
		return nil
	}
	return err
}

// Interact runs an interactive agent command, such as a login, on t with the account's
// variables, and returns an *ExitError when it fails.
func (h Host) Interact(ctx context.Context, name string, args []string, vars []EnvVar, t Terminal) error {
	path, err := h.Locate(name)
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, path, args...) //nolint:gosec // the agent's own binary, found on PATH
	cmd.Env = Apply(h.Environ, vars)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = t.In, t.Out, t.Err
	if cmd.Stdin == nil {
		cmd.Stdin = strings.NewReader("")
	}
	err = cmd.Run()
	if ctx.Err() != nil {
		return ctx.Err() // a cancelled login is not a failed one
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() >= 0 {
		return &ExitError{Name: name, Code: exit.ExitCode()}
	}
	return err
}

// limitedBuffer keeps the first maxProbe bytes and drops the rest, so a command that
// floods stdout neither blocks nor grows memory. The buffer is a field, not embedded:
// an embedded bytes.Buffer would lend its ReadFrom to io.Copy, which skips Write.
type limitedBuffer struct{ buf bytes.Buffer }

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if room := maxProbe - b.buf.Len(); room > 0 {
		b.buf.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}

// Bytes returns what was kept.
func (b *limitedBuffer) Bytes() []byte { return b.buf.Bytes() }
