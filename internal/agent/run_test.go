package agent

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func script(t *testing.T, name, body string) Host {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil { //nolint:gosec // a test program
		t.Fatal(err)
	}
	return Host{Find: func(string) (string, error) { return path, nil }, Environ: []string{"PATH=/usr/bin:/bin"}}
}

func TestDetect_UnreadableVersion(t *testing.T) {
	for name, body := range map[string]string{
		"no version": `echo "claude, built today"`,
		"fails":      `echo "1.2.3"; exit 2`,
	} {
		h := script(t, "claude", body)
		got, err := h.Detect(context.Background(), "claude")
		if !errors.Is(err, ErrUnknownVersion) || got.Path == "" || got.Version != "" {
			t.Errorf("%s: Detect = %+v, %v", name, got, err)
		}
	}
	if _, err := (Host{}).Detect(context.Background(), "claude"); !errors.Is(err, ErrNotInstalled) {
		t.Errorf("Detect without Find = %v", err)
	}
}

func TestProbe_KeepsTheExitCodeAndCapsOutput(t *testing.T) {
	h := script(t, "codex", `head -c 3000000 /dev/zero; echo oops >&2; exit 7`)
	path, _ := h.Locate("codex")
	out, code, err := h.Probe(context.Background(), path, nil, []EnvVar{Set("X", "1")})
	if err != nil || code != 7 || len(out) != maxProbe {
		t.Errorf("Probe = %d bytes, code %d, %v", len(out), code, err)
	}
}

// A command that ended well gave its answer, even when another process still holds its output.
func TestDetect_KeepsTheAnswerWhenTheOutputStaysOpen(t *testing.T) {
	h := script(t, "claude", "echo '2.1.300 (Claude Code)'\nsleep 5 &")
	inst, err := h.Detect(t.Context(), "claude")
	if err != nil || inst.Version != "2.1.300" {
		t.Errorf("Detect = %+v, %v; want version 2.1.300", inst, err)
	}
}

func TestProbe_Timeout(t *testing.T) {
	old := probeTimeout
	probeTimeout = 200 * time.Millisecond
	t.Cleanup(func() { probeTimeout = old })
	h := script(t, "codex", `sleep 5`)
	path, _ := h.Locate("codex")
	start := time.Now()
	if _, _, err := h.Probe(context.Background(), path, nil, nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Probe = %v, want a deadline", err)
	}
	if time.Since(start) > 3*time.Second {
		t.Error("Probe waited for the hung command")
	}
}

func TestProbe_AppliesTheAccountVariables(t *testing.T) {
	h := script(t, "codex", `echo "$CODEX_HOME ${CODEX_API_KEY-unset}"`)
	h.Environ = append(h.Environ, "CODEX_API_KEY=from-shell")
	path, _ := h.Locate("codex")
	out, _, err := h.Probe(context.Background(), path, nil, []EnvVar{Set("CODEX_HOME", "/acct"), Unset("CODEX_API_KEY")})
	if err != nil || strings.TrimSpace(string(out)) != "/acct unset" {
		t.Errorf("Probe = %q, %v", out, err)
	}
}

func TestInteract_ReportsTheExitCode(t *testing.T) {
	h := script(t, "claude", `read line; echo "got $line"; exit 3`)
	var out bytes.Buffer
	err := h.Interact(context.Background(), "claude", nil, nil, Terminal{In: strings.NewReader("hi\n"), Out: &out, Err: &out})
	var exit *ExitError
	if !errors.As(err, &exit) || exit.Code != 3 || out.String() != "got hi\n" {
		t.Fatalf("Interact = %v, output %q", err, out.String())
	}
	if exit.Error() == "" {
		t.Error("ExitError has no message")
	}
}

func TestInteract_CancelIsNotAFailure(t *testing.T) {
	h := script(t, "claude", `sleep 5`)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if err := h.Interact(ctx, "claude", nil, nil, Terminal{}); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Interact = %v, want the context's error", err)
	}
}

// A pre-release keeps its suffix, so compat's range check rejects it.
func TestDetect_KeepsAPreReleaseSuffix(t *testing.T) {
	h := script(t, "codex", `echo "codex-cli 0.174.0-alpha.2"`)
	got, err := h.Detect(context.Background(), "codex")
	if err != nil || got.Version != "0.174.0-alpha.2" {
		t.Errorf("Detect = %+v, %v", got, err)
	}
}

// The marker, not the clock, proves the group was killed: a slow machine under -race may take
// longer than the deadline to reap the group, so the time bound only checks that Probe did
// not wait for the script's own 5 s sleep.
func TestProbe_TimeoutKillsTheWholeGroup(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "child")
	// The child keeps stdout open and would touch the marker after the deadline.
	h := script(t, "claude", `(sleep 2; touch `+marker+`) & sleep 5`)
	path, _ := h.Locate("claude")
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, _, err := h.Probe(ctx, path, nil, nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Probe = %v, want a deadline", err)
	}
	if took := time.Since(start); took > 4*time.Second {
		t.Errorf("Probe took %v; it waited for the command instead of killing it", took)
	}
	// Past the moment the child would have touched the marker, with a margin.
	for time.Since(start) < 3500*time.Millisecond {
		if _, err := os.Stat(marker); err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("the child outlived the deadline")
	}
}
