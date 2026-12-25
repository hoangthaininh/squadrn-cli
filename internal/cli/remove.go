package cli

import (
	"context"
	"errors"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/ui"
)

type removeOptions struct{ dryRun, commit bool }

// removeFlags are the flags account remove and workspace remove share with their add.
func (a *app) removeFlags(cmd *cobra.Command, o *removeOptions) {
	f := cmd.Flags()
	f.BoolVar(&o.dryRun, "dry-run", false, msg.Text("help.flag.dry_run", nil))
	f.BoolVar(&o.commit, "commit", false, msg.Text("help.flag.commit", nil))
	f.BoolVarP(&a.yes, "yes", "y", false, msg.Text("help.flag.yes", nil))
	f.BoolVarP(&a.quiet, "quiet", "q", false, msg.Text("help.flag.quiet", nil))
	a.jsonFlag(cmd)
}

// removal is what account remove or workspace remove takes out of the profile.
type removal struct {
	kind, name string // kind: "account" or "workspace"
	tables     [][]string
	expect     func(*profile.Profile) // the same change to the profile as read
	done, note string                 // printed after the write; note may be empty
	commit     string                 // the commit's message
}

// remove takes tables out of the profile the way add appends one (ADR 0065): it shows the
// lines, asks, writes, commits when asked, and ends with sqd sync, which applies it. Files and
// sign-ins are not touched here.
func (a *app) remove(ctx context.Context, path string, r removal, o removeOptions) error {
	plan, err := profile.PlanRemoval(path, r.tables, r.expect, a.getenv)
	var e *msg.Error
	if errors.As(err, &e) && e.Code == "profile.not_removable" {
		e.Args["path"] = a.printer().Path(path)
	}
	if err != nil {
		return err
	}
	repo, offer, err := a.appendCommit(ctx, o.commit && !o.dryRun)
	if err != nil {
		return err
	}
	p := a.printer()
	p.Line(msg.Text("profile.remove", map[string]string{"path": p.Path(path)}))
	var lines []string
	for _, line := range lineDiff(splitLines(plan.Old), splitLines(plan.New)) {
		p.Line(strings.TrimRight(line, " "))
		lines = append(lines, strings.TrimPrefix(line, "  - "))
	}
	job := appendJob{kind: r.kind, name: r.name, path: path, table: strings.Join(lines, "\n") + "\n", dryRun: o.dryRun, removes: true}
	if o.dryRun {
		p.Line(msg.Text("apply.dry_run", nil))
		if a.json {
			return a.appendResult(job, false, false, nil)
		}
		return nil
	}
	ok, err := p.Confirm(msg.Text("profile.remove_confirm", nil), false)
	if err != nil {
		return err
	}
	if !ok {
		return ui.ErrDeclined
	}
	if err := a.editProfile(plan.Write); err != nil {
		return err
	}
	p.Line(r.done)
	if r.note != "" {
		p.Line(r.note)
	}
	return a.finishAppend(ctx, job, repo, o.commit, offer, r.commit, "sqd sync")
}
