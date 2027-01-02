// Package doctor checks a machine and its workspaces without spending tokens and without
// writing anything: the checks of "Kiểm chứng" for both adapters, the shim and "Hành vi hệ
// thống" in docs/spec.md (ADR 0023). Independent probes run in parallel, each with its own
// deadline, so a hung agent costs one line, not the whole run.
package doctor

import (
	"context"
	"errors"
	"runtime"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/workspace"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// Levels of a check, from best to worst. info reports a fact that needs no action.
const (
	LevelOK   = "ok"
	LevelInfo = "info"
	LevelWarn = "warn"
	LevelFail = "fail"
)

// DefaultTimeout bounds each probe. Probes run in parallel, and the whole run is cut at
// budget, so sqd doctor stays under the 3 s of the spec even when every agent hangs.
const (
	DefaultTimeout = 2 * time.Second
	budget         = 2700 * time.Millisecond
)

// Check is one line of sqd doctor and one element of data.checks in its JSON.
type Check struct {
	Scope   string     `json:"scope"`
	Level   string     `json:"level"`
	Area    string     `json:"area"`
	Message string     `json:"message"`
	Code    string     `json:"code"`
	Dir     string     `json:"-"` // the workspace's folder, for the heading of its scope
	Problem *msg.Error `json:"-"` // set for warn and fail
	// Private holds values in Message that sqd doctor --report must mask and cannot tell
	// from the profile, such as an organization name a sign-in reported.
	Private []string `json:"-"`
}

// Deps is everything Run reads from the machine, so that tests can fake each part.
type Deps struct {
	// Machine is the loaded profile with a Host whose Find skips the shims; nil when
	// ProfileErr says why the profile could not be loaded.
	Machine    *workspace.Machine
	ProfileErr error
	// HostErr says why squadrn could not describe its own binary to the adapters; the
	// account checks need it, so Machine is nil then too.
	HostErr error
	Dirs    xdg.Dirs
	Home    string
	Getenv  func(string) string
	GOOS    string
	Version string // squadrn's own
	Self    string // the running squadrn binary
	Only    string // check only this workspace; "" checks all
	// ManagedDir is the folder of Claude Code's managed settings files; "" is the system
	// folder of GOOS.
	ManagedDir string
	Timeout    time.Duration
	Now        time.Time
	// Approval compares the profile HEAD with trusted_commit: profile.not_approved when the
	// HEAD is not a commit the user approved, else nil. Nil skips the check.
	Approval func(ctx context.Context) *msg.Error
	// Completion reports the startup file of the user's shell and whether it loads the Tab
	// completion of sqd; file is "" for a shell squadrn does not edit. Nil skips the check.
	Completion func() (file string, on bool)
	// LoginShell reports the login file of a bash user that does not put the shims on PATH, or "". Nil
	// skips the check.
	LoginShell func() string
}

// Run performs every check and returns them in a fixed order: the machine first, then each
// workspace by name, whatever order the probes finished in.
func Run(ctx context.Context, d Deps) []Check {
	if d.Timeout <= 0 {
		d.Timeout = DefaultTimeout
	}
	if d.Now.IsZero() {
		d.Now = time.Now()
	}
	ctx, cancel := context.WithTimeout(ctx, max(budget, d.Timeout))
	defer cancel()
	r := &runner{d: d, ctx: ctx, sem: make(chan struct{}, max(4, runtime.NumCPU()))}
	p := r.probe()
	r.wg.Wait()
	checks := r.machine(p)
	if d.Machine != nil {
		checks = append(checks, r.workspaces(p)...)
	}
	return checks
}

// Failed reports whether any check is a warning or a failure: sqd doctor then exits 3.
func Failed(checks []Check) bool {
	return slices.ContainsFunc(checks, func(c Check) bool { return c.Problem != nil })
}

// Agents lists the agents the profile uses, in the order of profile.Agents.
func Agents(m *workspace.Machine) []profile.Agent {
	var used []profile.Agent
	for _, a := range profile.Agents() {
		for _, acct := range m.Profile.Accounts {
			if acct.Agent == a {
				used = append(used, a)
				break
			}
		}
	}
	return used
}

// runner runs probes in parallel, a few at a time, each under its own deadline.
type runner struct {
	d   Deps
	ctx context.Context
	sem chan struct{}
	wg  sync.WaitGroup
}

func (r *runner) spawn(f func(ctx context.Context)) {
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		select {
		case r.sem <- struct{}{}:
			defer func() { <-r.sem }()
		case <-r.ctx.Done():
			// Out of time before a slot freed up: the probe still runs, on the ended
			// context, so it records a timeout rather than leaving a zero value that
			// would read as an answer.
		}
		ctx, cancel := context.WithTimeout(r.ctx, r.d.Timeout)
		defer cancel()
		f(ctx)
	}()
}

// timedOut reports whether err is a probe's deadline.
func timedOut(err error) bool {
	return errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled)
}

// limit is how long a probe that timed out had: its own deadline, or the run's when the
// run ran out of time first.
func (r *runner) limit() time.Duration {
	if r.ctx.Err() != nil {
		return max(budget, r.d.Timeout)
	}
	return r.d.Timeout
}

// timeout is the problem of a probe that gave no answer in time.
func (r *runner) timeout(command string) *msg.Error {
	return msg.New("agent.timeout", map[string]string{
		"command": command, "seconds": strconv.FormatFloat(r.limit().Seconds(), 'f', -1, 64),
	})
}

// line is a check with a message and no problem.
func line(scope, level, area, message string) Check {
	return Check{Scope: scope, Level: level, Area: area, Message: message}
}

// problem is a warn or fail check whose message is the first line of e.
func problem(scope, level, area string, e *msg.Error) Check {
	what, _, _ := msg.Render(e)
	return Check{Scope: scope, Level: level, Area: area, Message: what, Code: e.Code, Problem: e}
}

// problemWith is a warn or fail check whose line is message rather than e's first line, as
// for the version and the secret lines of the spec's sample.
func problemWith(scope, level, area, message string, e *msg.Error) Check {
	return Check{Scope: scope, Level: level, Area: area, Message: message, Code: e.Code, Problem: e}
}

// asMsg returns err as a catalog error, or internal.unexpected when it is not one. A profile
// that breaks rules keeps its list of problems.
func asMsg(err error) *msg.Error {
	var invalid *profile.ValidationError
	if errors.As(err, &invalid) {
		e := msg.New("profile.invalid", map[string]string{"count": strconv.Itoa(len(invalid.Problems))})
		for _, pr := range invalid.Problems {
			e.Problems = append(e.Problems, msg.Problem{Path: pr.Path, Message: pr.Message})
		}
		return e
	}
	var e *msg.Error
	if errors.As(err, &e) {
		return e
	}
	return msg.New("internal.unexpected", map[string]string{"summary": err.Error()})
}
