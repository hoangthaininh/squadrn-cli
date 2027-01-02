package cli

import (
	"context"
	"errors"
	"maps"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/agent/claude"
	"github.com/hoangthaininh/squadrn-cli/internal/agent/codex"
	"github.com/hoangthaininh/squadrn-cli/internal/compat"
	"github.com/hoangthaininh/squadrn-cli/internal/config"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/session"
	"github.com/hoangthaininh/squadrn-cli/internal/shim"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
	"github.com/hoangthaininh/squadrn-cli/internal/ui"
	"github.com/hoangthaininh/squadrn-cli/internal/workspace"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// lockWait is how long a write command waits for another one (spec "Đồng thời").
const lockWait = 10 * time.Second

type syncOptions struct {
	dryRun, force bool
	workspace     string
	// signedOut, when set, receives the accounts left to sign in instead of the next steps
	// being printed: init's guide offers to sign them in (ADR 0044).
	signedOut *[]string
	adopt     *string  // the account to make the user's own ~/.claude, "" for none; nil keeps what config.toml says
	enter     bool     // Enter applies the plan: init's guide made all of it from answers given just now
	agreed    []string // a change to squadrn.toml, as its diff, that the user agreed to just now
}

func (a *app) newSyncCmd() *cobra.Command {
	var o syncOptions
	cmd := &cobra.Command{
		Use:     "sync",
		Short:   msg.Text("help.sync.short", nil),
		Example: msg.Text("help.sync.examples", nil),
		Args:    unknownCommand,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return a.runSync(cmd, o)
		},
	}
	f := cmd.Flags()
	f.BoolVar(&o.dryRun, "dry-run", false, msg.Text("help.flag.dry_run", nil))
	f.BoolVar(&o.force, "force", false, msg.Text("help.flag.force", nil))
	f.VarP((*nameFlag)(&o.workspace), "workspace", "w", msg.Text("help.flag.workspace", nil))
	f.BoolVarP(&a.yes, "yes", "y", false, msg.Text("help.flag.yes", nil))
	f.BoolVarP(&a.quiet, "quiet", "q", false, msg.Text("help.flag.quiet", nil))
	a.jsonFlag(cmd)
	return cmd
}

// runSync converges the machine on the profile (spec "Các lệnh còn lại", sync): lock, finish
// an interrupted run, load the profile, check agent versions, plan, print, ask, apply. A dry
// run plans the same way and writes nothing: no lock, no recovery, no file.
func (a *app) runSync(cmd *cobra.Command, o syncOptions) error {
	ctx := cmd.Context()
	home, err := xdg.Home(a.getenv)
	if err != nil {
		return msg.New("state.no_home", nil)
	}
	dirs := xdg.DirsFor(home, a.getenv)
	p := a.printer()
	if !o.dryRun {
		release, err := state.Lock(dirs.State, lockWait)
		if err != nil {
			return err
		}
		defer release()
		// Old session records only grow the folder sqd ps reads; one that cannot be deleted
		// waits for the next sync (ADR 0047).
		_, _ = session.NewStore(dirs.State).Prune(time.Now(), session.FileMtime)
		shim.PruneLaunch(dirs, time.Now())
	}
	manifest, err := state.LoadManifest(dirs.State)
	if err != nil {
		return err
	}
	if !o.dryRun {
		report, err := state.Recover(dirs.State, manifest)
		for _, path := range report.Conflicts {
			p.WarnLine(msg.Text("apply.recovery_conflict", map[string]string{"path": p.Path(path)}))
		}
		if report.Finished > 0 {
			p.Line(msg.Text("apply.recovered", map[string]string{"count": strconv.Itoa(report.Finished)}))
		}
		if err != nil {
			return err
		}
		state.Sweep(time.Hour, filepath.Join(dirs.Data, "core"), agent.ShimDir(dirs))
	}
	// Sync applies only content a person approved, and records it as the snapshot agents and
	// hooks read (ADR 0037).
	r, err := a.profileRepo()
	if err != nil {
		return err
	}
	src, err := a.approvedContent(ctx, r)
	if err != nil {
		return err
	}
	m := workspace.Machine{Profile: src.prof, Dirs: dirs, Version: Version()}
	adopt := o.adopt // what config.toml is to say, nil to leave it
	if adopt == nil {
		m = m.Adopt(r.cfg.AdoptClaude)
		if m.StaleAdoption != "" && a.getenv("SQUADRN_PROFILE_DIR") == "" { // not for a profile only tried out
			// Else a later account of that name would take ~/.claude over, unasked (ADR 0079).
			none := ""
			adopt = &none
		}
	} else if m = m.Adopt(*o.adopt); m.StaleAdoption != "" { // the profile changed since the command read it
		return msg.New("account.cannot_adopt", map[string]string{
			"name": *o.adopt, "reason": msg.Text("adopt.reason.kind", nil), "command": "sqd account list",
		})
	}
	// Last, as the snapshot: config.toml says so once the files are there.
	saveAdoption := func() error {
		if adopt == nil {
			return nil
		}
		return config.SetAdoptClaude(r.configPath, home, *adopt)
	}
	agreed, grants := false, []map[string]any{}
	var ask bool // a local profile changed since the last snapshot: the confirmation approves it
	if src.local {
		changes, err := snapshotChanges(dirs.State, r.dir, src)
		if err != nil {
			return err
		}
		// What the user saw and agreed to a moment ago is not asked again; anything else is.
		agreed = o.agreed != nil && len(changes) == 1 && changes[0].name == workspace.ProfileFile && slices.Equal(changes[0].diff, o.agreed)
		ask = len(changes) > 0 && !agreed
		for _, c := range changes {
			if agreed {
				break
			}
			p.Line(msg.Text("profile.changes", map[string]string{"path": p.Path(filepath.Join(r.dir, c.name))}))
			for _, line := range c.diff {
				p.Line(line)
			}
		}
		if ask {
			grants = a.sayGrants(snapshotProfile(dirs.State, r.dir, home), src.prof)
		}
	}
	if o.workspace != "" {
		if _, ok := m.Profile.Workspaces[o.workspace]; !ok {
			return a.unknownWorkspace(cmd, m.Profile, o.workspace)
		}
	}
	if m.Host, err = a.host(home, dirs); err != nil {
		return err
	}
	m.Host.OwnStatusLine = m.Adopted != "" && claude.HasStatusLine(home)
	m.Host.Instructions = src.instructions // what was approved, never the folder read again
	done := p.Progress(msg.Text("sync.progress_agents", nil))
	installs, err := checkAgents(ctx, m, o.force)
	done()
	if err != nil {
		return err
	}
	in := syncInput{m: m, home: home, only: o.workspace, commands: helpCommands(ctx, m.Host, installs)}
	desired, err := in.desired()
	if err != nil {
		return err
	}
	entries := len(manifest.Entries)
	pl, notices, err := state.Reconcile(desired, manifest, in.scope())
	if err != nil {
		return err
	}
	if len(pl) == 0 && !o.dryRun && len(manifest.Entries) != entries {
		// Reconcile forgot entries for what is already gone; Apply, which would save that,
		// does not run for an empty plan.
		if err := manifest.Save(); err != nil {
			return err
		}
	}
	in.order(pl)

	if !agreed || len(pl) > 0 {
		p.Plan(pl)
	}
	if o.adopt == nil && adopt != nil {
		p.Line(msg.Text("adopt.dropped", map[string]string{"account": m.StaleAdoption}))
	}
	var kept []map[string]any
	for _, n := range notices {
		switch {
		case n.Replaced:
			p.WarnLine(msg.Text("apply.replaced", map[string]string{"path": p.Path(n.Path)}))
		case n.Key != "":
			p.WarnLine(msg.Text("apply.kept_key", map[string]string{"key": n.Key, "path": p.Path(n.Path)}))
			kept = append(kept, map[string]any{"path": n.Path, "key": n.Key})
		default:
			p.WarnLine(msg.Text("apply.kept", map[string]string{"path": p.Path(n.Path)}))
			kept = append(kept, map[string]any{"path": n.Path, "key": nil})
		}
	}
	for _, name := range sortedKeys(m.Profile.Workspaces) {
		if o.workspace != "" && o.workspace != name {
			continue
		}
		if e := workspace.AdvisorProblem(m.Profile.Workspaces[name], a.getenv); e != nil {
			p.Warn(e)
		}
	}
	result := func(applied int) error {
		if !a.json {
			return nil
		}
		data := syncJSON(pl, applied, kept, o.dryRun)
		data["grants"] = grants
		if o.adopt != nil {
			data["adopted"] = nullable(*o.adopt)
		}
		return p.JSON(a.command, data, nil)
	}
	if len(pl) == 0 && !ask {
		if !o.dryRun {
			if err := saveAdoption(); err != nil {
				return err
			}
			if err := writeSnapshot(dirs.State, r.dir, src); err != nil {
				return err
			}
			a.syncNext(ctx, m, o.workspace, installs, o.signedOut)
		}
		return result(0)
	}
	if o.dryRun {
		p.Line(msg.Text("apply.dry_run", nil))
		return result(0)
	}
	question := msg.Text("plan.confirm", nil)
	if len(pl) == 0 {
		question = msg.Text("profile.approve_confirm", nil)
	}
	ok, err := p.Confirm(question, o.enter)
	if err != nil {
		return err
	}
	if !ok {
		return ui.ErrDeclined
	}
	if len(pl) > 0 {
		sig, stop := signal.NotifyContext(ctx, os.Interrupt)
		defer stop()
		if err := pl.Apply(manifest, state.ApplyOptions{Stamp: time.Now(), Done: sig.Done()}); err != nil {
			if errors.Is(err, state.ErrInterrupted) {
				return ui.ErrCancelled
			}
			return err
		}
		p.Line(msg.Text("apply.done", map[string]string{"count": strconv.Itoa(len(pl))}))
		sayHooksToReview(p, m, pl)
	}
	// Last, so agents never run on a profile whose files are not written yet.
	if err := saveAdoption(); err != nil {
		return err
	}
	if err := writeSnapshot(dirs.State, r.dir, src); err != nil {
		return err
	}
	a.syncNext(ctx, m, o.workspace, installs, o.signedOut)
	return result(len(pl))
}

// sayHooksToReview tells the user, when pl wrote a Codex account's hooks, that Codex skips
// them until they are reviewed there: squadrn never does that for the user (ADR 0072).
func sayHooksToReview(p *ui.Printer, m workspace.Machine, pl state.Plan) {
	c := codex.New(m.Homes(), m.Profile.Tiers.Codex, m.Host)
	for _, change := range pl {
		if change.Action == state.ActionDelete || filepath.Base(change.Path) != codex.HooksFile || change.Account == "" {
			continue
		}
		if n, err := c.HooksToReview(filepath.Dir(change.Path)); err == nil && n > 0 {
			p.Line(msg.Text("sync.codex_hooks", map[string]string{"account": change.Account}))
		}
	}
}

// nameFlag is a string flag shown with the value name "name".
type nameFlag string

func (n *nameFlag) String() string     { return string(*n) }
func (n *nameFlag) Type() string       { return "name" }
func (n *nameFlag) Set(v string) error { *n = nameFlag(v); return nil }

func syncJSON(pl state.Plan, applied int, kept []map[string]any, dryRun bool) map[string]any {
	changes := make([]map[string]any, 0, len(pl))
	for _, c := range pl {
		changes = append(changes, map[string]any{"action": string(c.Action), "path": c.Path, "account": nullable(c.Account)})
	}
	if kept == nil {
		kept = []map[string]any{}
	}
	return map[string]any{"changes": changes, "applied": applied, "kept": kept, "dry_run": dryRun}
}

func (a *app) unknownWorkspace(cmd *cobra.Command, p *profile.Profile, name string) error {
	detail := msg.Text("usage.unknown_workspace", map[string]string{"name": name})
	if folder, err := a.profileFolder(); err == nil {
		if _, added := folder.Profile.Workspaces[name]; added {
			return msg.New("usage.invalid", map[string]string{
				"detail":  msg.Text("usage.workspace_not_synced", map[string]string{"name": name}),
				"command": commandPath(cmd), "why": msg.Text("usage.why_not_synced", nil), "fix": "sqd sync",
			})
		}
	}
	return unknownName(cmd, detail, name, slices.Collect(maps.Keys(p.Workspaces)), msg.Text("usage.why_workspace", nil), "sqd workspace list")
}

// checkAgents finds each agent the profile uses and stops when squadrn does not accept its
// version: older than the tested range, at its ceiling or past it, or unreadable; force
// skips the check. An agent that is not installed is skipped: sync still writes its
// configuration.
func checkAgents(ctx context.Context, m workspace.Machine, force bool) (map[string]agent.Install, error) {
	used := map[string]bool{}
	for _, acct := range m.Profile.Accounts {
		used[string(acct.Agent)] = true
	}
	installs := map[string]agent.Install{}
	for _, ad := range m.Adapters() {
		if !used[ad.Name()] {
			continue
		}
		inst, err := ad.Detect(ctx)
		switch {
		case errors.Is(err, agent.ErrNotInstalled):
			continue
		case errors.Is(err, agent.ErrUnknownVersion):
			inst.Version = msg.Text("version.unknown", nil)
		case err != nil:
			return nil, execFailed(ad.Name(), err)
		}
		installs[ad.Name()] = inst
		if force {
			continue
		}
		if e := versionProblem(ad.Name(), inst.Version); e != nil {
			return nil, e
		}
	}
	return installs, nil
}

// versionProblem is the error for an agent version squadrn does not accept, or nil for a
// tested one or one below the ceiling (ADR 0032).
func versionProblem(name, version string) *msg.Error {
	c, _ := compat.For(name)
	switch c.Fit(version) {
	case compat.FitOlder:
		return msg.New("agent.version_unsupported", map[string]string{"agent": name, "version": version, "min": c.MinVersion})
	case compat.FitNewer:
		return msg.New("agent.version_untested", map[string]string{
			"agent": name, "version": version, "min": c.MinVersion, "max": c.MaxVersion, "ceiling": c.Ceiling,
		})
	case compat.FitUnreadable:
		return msg.New("agent.version_unreadable", map[string]string{"agent": name})
	}
	return nil
}
