package cli

import (
	"os"
	"runtime"
	"slices"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"github.com/hoangthaininh/squadrn-cli/internal/doctor"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/ui"
	"github.com/hoangthaininh/squadrn-cli/internal/workspace"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

func (a *app) newDoctorCmd() *cobra.Command {
	var only string
	cmd := &cobra.Command{
		Use:     "doctor",
		Short:   msg.Text("help.doctor.short", nil),
		Example: msg.Text("help.doctor.examples", nil),
		Args:    unknownCommand,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return a.runDoctor(cmd, only)
		},
	}
	f := cmd.Flags()
	f.VarP((*nameFlag)(&only), "workspace", "w", msg.Text("help.flag.workspace", nil))
	f.BoolVarP(&a.quiet, "quiet", "q", false, msg.Text("help.flag.quiet", nil))
	a.jsonFlag(cmd)
	return cmd
}

// runDoctor checks the machine and its workspaces (spec "sqd doctor"). It writes nothing,
// takes no lock and opens no network connection; a profile that does not load is reported
// as a failed check, so the rest of the machine is still checked.
func (a *app) runDoctor(cmd *cobra.Command, only string) error {
	home, err := xdg.Home(a.getenv)
	if err != nil {
		return msg.New("state.no_home", nil)
	}
	dirs := xdg.DirsFor(home, a.getenv)
	self, _ := os.Executable()
	d := doctor.Deps{
		Dirs: dirs, Home: home, Getenv: a.getenv, GOOS: runtime.GOOS,
		Version: Version(), Self: self, Only: only, Timeout: doctorTimeout, Approval: a.notApproved, Completion: a.completionOn,
	}
	m, err := workspace.Load(dirs, home, a.getenv, Version())
	if err != nil {
		d.ProfileErr = err
	} else {
		if _, ok := m.Profile.Workspaces[only]; only != "" && !ok {
			return unknownWorkspace(cmd, m.Profile, only)
		}
		// Without its own binary the account checks cannot run; the rest still can.
		if m.Host, err = a.host(home, dirs); err != nil {
			d.HostErr = err
		} else {
			d.Machine = &m
		}
	}
	p := a.printer()
	done := p.Progress(msg.Text("doctor.progress", nil))
	checks := doctor.Run(cmd.Context(), d)
	done()
	if a.json {
		if err := a.doctorJSON(checks); err != nil {
			return err
		}
	} else {
		a.printDoctor(checks, d.Machine)
	}
	if doctor.Failed(checks) {
		return exitCode(exitCheckFailed)
	}
	return nil
}

// doctorTimeout bounds each probe of sqd doctor; tests shorten it.
var doctorTimeout = doctor.DefaultTimeout

// SetProbeTimeout replaces the deadline of each probe of sqd doctor and of the sign-in check
// after sync. Only the end-to-end tests call it: their binary runs with coverage on a shared
// runner, where a probe of the launcher can take longer than a person's machine ever does.
func SetProbeTimeout(d time.Duration) { doctorTimeout = d }

func (a *app) doctorJSON(checks []doctor.Check) error {
	var errs []*msg.Error
	for _, c := range checks {
		if c.Problem != nil {
			errs = append(errs, c.Problem)
		}
	}
	if checks == nil {
		checks = []doctor.Check{}
	}
	return a.printer().JSON(a.command, map[string]any{"checks": checks}, errs)
}

// printDoctor prints the checks under a heading per scope, each problem with its code and
// what fixes it, the checks to run by hand, the counts, and the commands that fix the
// problems, each once.
func (a *app) printDoctor(checks []doctor.Check, m *workspace.Machine) {
	p := a.printer()
	areas := make([]string, len(checks))
	for i, c := range checks {
		areas[i] = c.Area
	}
	p.AlignAreas(areas)
	scope := ""
	for _, c := range checks {
		if c.Scope != scope {
			if scope != "" {
				p.Line("")
			}
			heading := c.Scope
			if c.Dir != "" {
				heading += "  (" + p.Path(c.Dir) + ")"
			}
			p.Heading(heading)
			scope = c.Scope
		}
		p.Status(c.Level, c.Area, c.Message)
		if c.Problem != nil {
			for _, pr := range c.Problem.Problems {
				p.Line("    " + ui.ProblemLine(pr))
			}
			p.Fix(c.Level, c.Problem)
		}
	}
	if m != nil {
		a.printManual(doctor.Agents(m))
	}
	p.Line("")
	var fail, warn int
	var next []string
	for _, level := range []string{doctor.LevelFail, doctor.LevelWarn} {
		for _, c := range checks {
			if c.Level != level || c.Problem == nil {
				continue
			}
			if level == doctor.LevelFail {
				fail++
			} else {
				warn++
			}
			if command, _ := msg.RunParts(c.Problem); command != "" && !slices.Contains(next, command) {
				next = append(next, command)
			}
		}
	}
	if fail+warn == 0 {
		p.Line(msg.Text("doctor.clean", nil))
		return
	}
	p.Line(msg.Text("doctor.summary", map[string]string{"fail": strconv.Itoa(fail), "warn": strconv.Itoa(warn)}))
	// Each command once, failures first: one command often fixes several lines.
	p.NextSteps(next)
}

// printManual lists the checks that need a session, which doctor never opens.
func (a *app) printManual(used []profile.Agent) {
	if len(used) == 0 {
		return
	}
	p := a.printer()
	p.Line("")
	p.Heading(msg.Text("doctor.manual", nil))
	if slices.Contains(used, profile.AgentClaude) {
		p.Line("  " + msg.Text("doctor.manual.claude", nil))
	}
	if slices.Contains(used, profile.AgentCodex) {
		p.Line("  " + msg.Text("doctor.manual.codex", nil))
		p.Line("  " + msg.Text("doctor.manual.codex_instructions", nil))
	}
}
