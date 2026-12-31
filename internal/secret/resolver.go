package secret

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Timeout bounds one resolution, a password prompt or a biometric check included.
const Timeout = 30 * time.Second

// timeout is Timeout, shortened by tests.
var timeout = Timeout

// An unattended resolution ends within unattendedTimeout plus unattendedDelay, two seconds
// together: Claude Code expects a launcher to reach exec in about three (Corporate launcher).
const (
	unattendedTimeout = 1500 * time.Millisecond
	unattendedDelay   = 500 * time.Millisecond
)

// maxOutput bounds what is read from a backend; a key is far smaller.
const maxOutput = 1 << 20

// Reasons a reference could not be resolved. None of them carries output of the backend.
var (
	ErrInvalid      = errors.New("not a valid secret reference")
	ErrNotInstalled = errors.New("program not found on PATH")
	ErrTimeout      = errors.New("no answer in time")
	ErrEmpty        = errors.New("empty value")
	ErrUnset        = errors.New("variable not set")
	ErrTooLarge     = errors.New("output too large")
	ErrInterrupted  = errors.New("stopped by a signal")
)

// ExitError reports a backend program that exited with a non-zero status.
type ExitError struct{ Code int }

func (e *ExitError) Error() string { return "exit status " + strconv.Itoa(e.Code) }

// Error reports a reference that could not be resolved, and why. It never holds a value or
// any output of the backend, so it is safe to print.
type Error struct {
	Ref     Ref
	Backend string
	Program string // the program that was run; empty for env
	Reason  error  // one of the Err* values, an *ExitError, or context.Canceled
}

func (e *Error) Error() string {
	return "secret " + string(e.Ref) + ": " + e.Reason.Error()
}

func (e *Error) Unwrap() error { return e.Reason }

// Resolver turns a reference into its value.
type Resolver interface {
	Resolve(ctx context.Context, r Ref) (Value, error)
}

// For returns the resolver of r's backend. An invalid r is an *Error with ErrInvalid.
func For(r Ref) (Resolver, error) {
	if !r.Valid() {
		return nil, &Error{Ref: r, Backend: r.Backend(), Reason: ErrInvalid}
	}
	if r.Backend() == BackendEnv {
		return envResolver{lookup: os.LookupEnv}, nil
	}
	return programResolver{run: runProgram}, nil
}

// ForUnattended is For where nobody can answer a prompt and little time is left, as in the
// launcher: it ends within two seconds, and pass fails at once instead of asking for a
// passphrase gpg-agent does not hold (ADR 0078).
func ForUnattended(r Ref) (Resolver, error) {
	res, err := For(r)
	if p, ok := res.(programResolver); ok {
		p.unattended = true
		return p, nil
	}
	return res, err
}

// envResolver reads env: references from the environment of this process.
type envResolver struct {
	lookup func(string) (string, bool)
}

func (e envResolver) Resolve(_ context.Context, r Ref) (Value, error) {
	fail := func(reason error) (Value, error) {
		return Value{}, &Error{Ref: r, Backend: r.Backend(), Reason: reason}
	}
	s, loc, _ := r.parse()
	if !r.Valid() || s.backend != BackendEnv {
		return fail(ErrInvalid)
	}
	v, ok := e.lookup(loc)
	switch {
	case !ok:
		return fail(ErrUnset)
	case v == "":
		return fail(ErrEmpty)
	}
	return newValue([]byte(v)), nil
}

// runFunc runs a backend program and returns its stdout.
type runFunc func(ctx context.Context, c command) ([]byte, error)

// programResolver reads pass:, keychain: and op:// references by running their program.
type programResolver struct {
	run        runFunc
	unattended bool
}

func (p programResolver) Resolve(ctx context.Context, r Ref) (Value, error) {
	c, err := r.command()
	if !r.Valid() || err != nil {
		return Value{}, &Error{Ref: r, Backend: r.Backend(), Reason: ErrInvalid}
	}
	fail := func(reason error) (Value, error) {
		return Value{}, &Error{Ref: r, Backend: r.Backend(), Program: c.name, Reason: reason}
	}
	limit := timeout
	if p.unattended {
		c.unattended, limit = true, min(timeout, unattendedTimeout)
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	out, err := p.run(ctx, c)
	defer clear(out) // the value is copied out below; leave no second copy behind
	if err != nil {
		return fail(err)
	}
	line := out
	if c.firstLine {
		line, _, _ = bytes.Cut(out, []byte("\n"))
	}
	line = bytes.TrimSuffix(line, []byte("\n"))
	line = bytes.TrimSuffix(line, []byte("\r"))
	if len(line) == 0 {
		return fail(ErrEmpty)
	}
	return newValue(bytes.Clone(line)), nil
}

// passOptsVar holds options pass hands to gpg.
const passOptsVar = "PASSWORD_STORE_GPG_OPTS"

// runProgram runs c with the environment of this process, an empty stdin and stderr thrown
// away, and returns its stdout. Only stdout carries the value: stderr may echo the reference
// or a prompt, and is never shown, so nothing a backend prints can leak through squadrn.
func runProgram(ctx context.Context, c command) ([]byte, error) {
	path, err := exec.LookPath(c.name)
	if err != nil {
		return nil, ErrNotInstalled
	}
	cmd := exec.CommandContext(ctx, path, c.args...) //nolint:gosec // the program and its arguments come from a validated reference
	out := &capped{limit: maxOutput}
	cmd.Stdout = out
	cmd.WaitDelay = time.Second // a backend's child keeping stdout open must not hang us
	if c.unattended {
		cmd.WaitDelay = unattendedDelay
		cmd.Env = append(os.Environ(), passOptsVar+"="+strings.TrimSpace(os.Getenv(passOptsVar)+" --pinentry-mode=error"))
	}
	err = cmd.Run()
	if errors.Is(err, exec.ErrWaitDelay) && cmd.ProcessState != nil && cmd.ProcessState.Success() {
		// The program answered and exited; a child it left behind, such as gpg-agent, still
		// holds its stdout. What it wrote before exiting is the answer.
		err = nil
	}
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		clear(out.buf)
		return nil, ErrTimeout
	case ctx.Err() != nil:
		clear(out.buf)
		return nil, ctx.Err()
	case out.over:
		clear(out.buf)
		return nil, ErrTooLarge
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		clear(out.buf)
		if exit.ExitCode() < 0 { // killed by a signal, such as Ctrl-C at a password prompt
			return nil, ErrInterrupted
		}
		return nil, &ExitError{Code: exit.ExitCode()}
	}
	if err != nil {
		clear(out.buf)
		return nil, err
	}
	return out.buf, nil
}

// capped keeps at most limit bytes and drops the rest, so a runaway backend cannot fill
// memory; over records that something was dropped. It reads the pipe itself (ReadFrom), so
// no copy buffer of os/exec ever holds the value, and it zeroes every array it outgrows.
type capped struct {
	buf   []byte
	limit int
	over  bool
}

// initialCap fits any key in the first array, so growing is rare.
const initialCap = 4 << 10

// ReadFrom reads r to its end. Bytes past the limit are read into a scratch array that is
// zeroed, so the program can finish instead of blocking on a full pipe.
func (c *capped) ReadFrom(r io.Reader) (int64, error) {
	var total int64
	scratch := make([]byte, initialCap)
	defer clear(scratch)
	for {
		if len(c.buf) == cap(c.buf) && cap(c.buf) < c.limit {
			grown := make([]byte, len(c.buf), min(max(2*cap(c.buf), initialCap), c.limit))
			copy(grown, c.buf)
			clear(c.buf)
			c.buf = grown
		}
		full := len(c.buf) == c.limit
		dst := c.buf[len(c.buf):cap(c.buf)]
		if full {
			dst = scratch
		}
		n, err := r.Read(dst)
		total += int64(n)
		if full && n > 0 {
			c.over = true
			clear(scratch[:n])
		} else {
			c.buf = c.buf[:len(c.buf)+n]
		}
		if errors.Is(err, io.EOF) {
			return total, nil
		}
		if err != nil {
			return total, err
		}
	}
}

// Write is ReadFrom for a caller that writes; it reports every byte as written.
func (c *capped) Write(p []byte) (int, error) {
	_, err := c.ReadFrom(bytes.NewReader(p))
	return len(p), err
}
