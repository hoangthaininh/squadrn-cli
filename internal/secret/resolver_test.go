package secret

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// fakeRun records the program it was asked to run and answers with out and err.
type fakeRun struct {
	got command
	out string
	err error
}

func (f *fakeRun) run(_ context.Context, c command) ([]byte, error) {
	f.got = c
	return []byte(f.out), f.err
}

func TestResolve_EachProgramBackend(t *testing.T) {
	tests := []struct {
		ref      Ref
		out      string
		wantName string
		wantArgs []string
	}{
		{"pass:openai/acme-ci", sentinel + "\nurl: example.com\nuser: me\n", "pass", []string{"show", "openai/acme-ci"}},
		{"pass:crlf", sentinel + "\r\nnotes", "pass", []string{"show", "crlf"}},
		{"keychain:squadrn/openai-acme-ci", sentinel + "\n", "security", []string{"find-generic-password", "-s", "squadrn", "-a", "openai-acme-ci", "-w"}},
		{"keychain:squadrn/no-newline", sentinel, "security", []string{"find-generic-password", "-s", "squadrn", "-a", "no-newline", "-w"}},
		{"op://Dev/OpenAI CI/credential", sentinel + "\n", "op", []string{"read", "op://Dev/OpenAI CI/credential"}},
	}
	for _, tt := range tests {
		f := &fakeRun{out: tt.out}
		v, err := programResolver{run: f.run}.Resolve(context.Background(), tt.ref)
		if err != nil {
			t.Errorf("%s: %v", tt.ref, err)
			continue
		}
		if string(v.Reveal()) != sentinel {
			t.Errorf("%s: value = %q", tt.ref, v.Reveal())
		}
		if f.got.name != tt.wantName || !slices.Equal(f.got.args, tt.wantArgs) {
			t.Errorf("%s: ran %s %q", tt.ref, f.got.name, f.got.args)
		}
		for _, arg := range f.got.args {
			if strings.Contains(arg, sentinel) {
				t.Errorf("%s: the value is in an argument", tt.ref)
			}
		}
	}
}

func TestResolve_Failures(t *testing.T) {
	tests := []struct {
		name   string
		ref    Ref
		out    string
		runErr error
		want   error
	}{
		{"empty output", "pass:a", "", nil, ErrEmpty},
		{"empty first line", "pass:a", "\n" + sentinel, nil, ErrEmpty},
		{"only a newline", "keychain:s/a", "\n", nil, ErrEmpty},
		{"exit status", "op://v/i/f", sentinel, &ExitError{Code: 1}, &ExitError{}},
		{"not installed", "pass:a", "", ErrNotInstalled, ErrNotInstalled},
		{"timeout", "pass:a", "", ErrTimeout, ErrTimeout},
		{"invalid ref", "pass:-x", "", nil, ErrInvalid},
		{"env ref given to a program backend", "env:K", "", nil, ErrInvalid},
	}
	for _, tt := range tests {
		_, err := programResolver{run: (&fakeRun{out: tt.out, err: tt.runErr}).run}.Resolve(context.Background(), tt.ref)
		var e *Error
		if !errors.As(err, &e) || e.Ref != tt.ref || e.Backend != tt.ref.Backend() {
			t.Errorf("%s: err = %#v", tt.name, err)
			continue
		}
		var exit *ExitError
		if errors.As(tt.want, &exit) {
			if !errors.As(err, &exit) || exit.Code != 1 {
				t.Errorf("%s: err = %v, want an ExitError", tt.name, err)
			}
		} else if !errors.Is(err, tt.want) {
			t.Errorf("%s: err = %v, want %v", tt.name, err, tt.want)
		}
		if strings.Contains(err.Error(), sentinel) {
			t.Errorf("%s: the error holds the value: %v", tt.name, err)
		}
	}
}

func TestResolve_Env(t *testing.T) {
	env := map[string]string{"KEY": sentinel, "EMPTY": ""}
	r := envResolver{lookup: func(k string) (string, bool) { v, ok := env[k]; return v, ok }}
	if v, err := r.Resolve(context.Background(), "env:KEY"); err != nil || string(v.Reveal()) != sentinel {
		t.Fatalf("env:KEY = %q, %v", v.Reveal(), err)
	}
	for ref, want := range map[Ref]error{"env:MISSING": ErrUnset, "env:EMPTY": ErrEmpty, "pass:x": ErrInvalid, "env:1X": ErrInvalid} {
		if _, err := r.Resolve(context.Background(), ref); !errors.Is(err, want) {
			t.Errorf("%s: err = %v, want %v", ref, err, want)
		}
	}
}

func TestFor_PicksTheBackend(t *testing.T) {
	for ref, want := range map[Ref]string{"pass:a": "program", "keychain:s/a": "program", "op://v/i/f": "program", "env:K": "env"} {
		r, err := For(ref)
		if err != nil {
			t.Fatalf("For(%s): %v", ref, err)
		}
		got := "program"
		if _, ok := r.(envResolver); ok {
			got = "env"
		}
		if got != want {
			t.Errorf("For(%s) = %T", ref, r)
		}
	}
	if _, err := For("sk-ant-api03-x"); !errors.Is(err, ErrInvalid) {
		t.Errorf("For(value) = %v", err)
	}
}

// writeProgram puts an executable shell script called name into dir.
func writeProgram(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body), 0o700); err != nil { //nolint:gosec // a test program
		t.Fatal(err)
	}
}

func TestRunProgram(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir+":/usr/bin:/bin")
	argsFile := filepath.Join(dir, "args")
	writeProgram(t, dir, "fake-ok", `printf '%s\n' "$@" > `+argsFile+`; echo `+sentinel+`; echo note`)
	writeProgram(t, dir, "fake-fail", `echo `+sentinel+` >&2; exit 3`)
	writeProgram(t, dir, "fake-slow", `sleep 5`)
	writeProgram(t, dir, "fake-big", `head -c 2000000 /dev/zero | tr '\0' a`)
	writeProgram(t, dir, "fake-stdin", `if read -r line; then echo got-input; else echo no-input; fi`)
	writeProgram(t, dir, "fake-daemon", `(sleep 5) & echo `+sentinel)
	writeProgram(t, dir, "fake-killed", `kill -9 $$`)

	out, err := runProgram(context.Background(), command{name: "fake-ok", args: []string{"show", "a b"}})
	if err != nil || string(out) != sentinel+"\nnote\n" {
		t.Fatalf("fake-ok = %q, %v", out, err)
	}
	if args, _ := os.ReadFile(argsFile); string(args) != "show\na b\n" {
		t.Errorf("arguments = %q", args)
	}
	var exit *ExitError
	if _, err := runProgram(context.Background(), command{name: "fake-fail"}); !errors.As(err, &exit) || exit.Code != 3 || strings.Contains(err.Error(), sentinel) {
		t.Errorf("fake-fail = %v", err)
	}
	if _, err := runProgram(context.Background(), command{name: "fake-missing"}); !errors.Is(err, ErrNotInstalled) {
		t.Errorf("missing = %v", err)
	}
	if _, err := runProgram(context.Background(), command{name: "fake-big"}); !errors.Is(err, ErrTooLarge) {
		t.Errorf("big = %v", err)
	}
	if out, err := runProgram(context.Background(), command{name: "fake-stdin"}); err != nil || string(out) != "no-input\n" {
		t.Errorf("stdin = %q, %v; a backend must not read the user's input", out, err)
	}
	// A child left holding stdout, as gpg-agent does, does not turn an answer into a failure.
	if out, err := runProgram(context.Background(), command{name: "fake-daemon"}); err != nil || string(out) != sentinel+"\n" {
		t.Errorf("daemon = %q, %v", out, err)
	}
	if _, err := runProgram(context.Background(), command{name: "fake-killed"}); !errors.Is(err, ErrInterrupted) {
		t.Errorf("killed = %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := runProgram(ctx, command{name: "fake-slow"}); !errors.Is(err, ErrTimeout) {
		t.Errorf("slow = %v", err)
	}
	if time.Since(start) > 3*time.Second {
		t.Errorf("a timed-out program held the caller for %v", time.Since(start))
	}
	cancelled, stop := context.WithCancel(context.Background())
	stop()
	if _, err := runProgram(cancelled, command{name: "fake-slow"}); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled = %v", err)
	}
}

// Unattended, pass gets the option that makes gpg fail instead of asking, beside the user's
// own, and a program that hangs is given up in time for the launcher to reach exec.
func TestForUnattended(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir+":/usr/bin:/bin")
	t.Setenv(passOptsVar, "--quiet")
	resolve := func(find func(Ref) (Resolver, error)) (string, error) {
		r, err := find("pass:claude/acme")
		if err != nil {
			t.Fatal(err)
		}
		v, err := r.Resolve(context.Background(), "pass:claude/acme")
		if err != nil {
			return "", err
		}
		return string(v.Reveal()), nil
	}
	writeProgram(t, dir, "pass", `echo "$PASSWORD_STORE_GPG_OPTS"`)
	if got, err := resolve(ForUnattended); err != nil || got != "--quiet --pinentry-mode=error" {
		t.Errorf("unattended options = %q, %v", got, err)
	}
	if got, err := resolve(For); err != nil || got != "--quiet" {
		t.Errorf("options = %q, %v; a person can answer the prompt", got, err)
	}
	writeProgram(t, dir, "pass", `sleep 10`)
	start := time.Now()
	if _, err := resolve(ForUnattended); !errors.Is(err, ErrTimeout) {
		t.Errorf("slow = %v", err)
	}
	if took := time.Since(start); took > 4*time.Second {
		t.Errorf("a hanging backend held the launcher for %v", took)
	}
	t.Setenv("SQD_TEST_TOKEN", sentinel)
	r, err := ForUnattended("env:SQD_TEST_TOKEN")
	if err != nil {
		t.Fatal(err)
	}
	if v, err := r.Resolve(context.Background(), "env:SQD_TEST_TOKEN"); err != nil || string(v.Reveal()) != sentinel {
		t.Errorf("env = %v", err)
	}
	if _, err := ForUnattended("sk-ant-oat01-x"); !errors.Is(err, ErrInvalid) {
		t.Errorf("ForUnattended(value) = %v", err)
	}
}

func TestResolve_AppliesItsOwnDeadline(t *testing.T) {
	old := timeout
	timeout = 50 * time.Millisecond
	t.Cleanup(func() { timeout = old })
	slow := func(ctx context.Context, _ command) ([]byte, error) {
		<-ctx.Done()
		return nil, ErrTimeout
	}
	if _, err := (programResolver{run: slow}).Resolve(context.Background(), "pass:a"); !errors.Is(err, ErrTimeout) {
		t.Fatalf("err = %v", err)
	}
}

func TestCapped_KeepsTheLimitAndDrainsTheRest(t *testing.T) {
	c := &capped{limit: 10}
	n, err := c.ReadFrom(strings.NewReader(strings.Repeat("a", 25000)))
	if err != nil || n != 25000 || string(c.buf) != "aaaaaaaaaa" || !c.over {
		t.Fatalf("n %d, err %v, kept %q, over %v", n, err, c.buf, c.over)
	}
	small := &capped{limit: maxOutput}
	if _, err := small.Write([]byte(sentinel)); err != nil || string(small.buf) != sentinel || small.over {
		t.Fatalf("small = %q, %v", small.buf, err)
	}
	grow := &capped{limit: maxOutput}
	if _, err := grow.ReadFrom(strings.NewReader(strings.Repeat("b", 3*initialCap+1))); err != nil || len(grow.buf) != 3*initialCap+1 || grow.over {
		t.Fatalf("grown to %d, over %v, %v", len(grow.buf), grow.over, err)
	}
	if _, err := (&capped{limit: 10}).ReadFrom(iotestErr{}); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("read error = %v", err)
	}
}

type iotestErr struct{}

func (iotestErr) Read([]byte) (int, error) { return 0, os.ErrClosed }
