package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hoangthaininh/squadrn-cli/internal/config"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
	"github.com/hoangthaininh/squadrn-cli/internal/ui"
	"github.com/hoangthaininh/squadrn-cli/internal/workspace"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

func (a *app) newProfileCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "profile",
		Short:   msg.Text("help.profile.short", nil),
		Example: msg.Text("help.profile.examples", nil),
		Args:    unknownCommand,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	cmd.AddCommand(a.newProfilePullCmd(), a.newProfileStatusCmd(), a.newProfilePathCmd())
	return cmd
}

// profileRepo is the profile's folder with what config.toml says about it.
type profileRepo struct {
	home, dir, path, configPath string
	cfg                         config.Config
	dirs                        xdg.Dirs
}

func (a *app) profileRepo() (profileRepo, error) {
	home, err := xdg.Home(a.getenv)
	if err != nil {
		return profileRepo{}, msg.New("state.no_home", nil)
	}
	r := profileRepo{home: home, dirs: xdg.DirsFor(home, a.getenv)}
	if r.path, err = workspace.ProfilePath(r.dirs, home, a.getenv); err != nil {
		return r, err
	}
	r.dir = filepath.Dir(r.path)
	r.configPath = filepath.Join(r.dirs.Config, config.FileName)
	r.cfg, err = config.Load(r.configPath, home)
	return r, err
}

func (a *app) newProfilePullCmd() *cobra.Command {
	var o pullOptions
	cmd := &cobra.Command{
		Use:     "pull",
		Short:   msg.Text("help.profile.pull.short", nil),
		Example: msg.Text("help.profile.pull.examples", nil),
		Args:    unknownCommand,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return a.runProfilePull(cmd, o)
		},
	}
	f := cmd.Flags()
	f.BoolVar(&o.dryRun, "dry-run", false, msg.Text("help.flag.dry_run_pull", nil))
	f.BoolVar(&o.sync, "sync", false, msg.Text("help.flag.sync", nil))
	f.BoolVarP(&a.yes, "yes", "y", false, msg.Text("help.flag.yes", nil))
	f.BoolVarP(&a.quiet, "quiet", "q", false, msg.Text("help.flag.quiet", nil))
	a.jsonFlag(cmd)
	cmd.MarkFlagsMutuallyExclusive("sync", "dry-run")
	cmd.MarkFlagsMutuallyExclusive("sync", "json")
	return cmd
}

type pullOptions struct{ dryRun, sync bool }

// runProfilePull approves the profile's new commits and goes on to sync, which shows its plan
// and asks before it applies them: with --sync, or on a terminal when commits were approved
// there (ADR 0070). --yes alone approves and stops, so it never applies more than it says.
func (a *app) runProfilePull(cmd *cobra.Command, o pullOptions) error {
	approved, err := a.pullProfile(cmd.Context(), o.dryRun)
	if err != nil {
		return err
	}
	p := a.printer()
	if !o.sync && (!approved || a.yes || !p.Interactive()) {
		if approved {
			p.Next("sqd sync --dry-run")
		}
		return nil
	}
	err = a.runSync(cmd, syncOptions{})
	if errors.Is(err, ui.ErrDeclined) && !o.sync {
		p.Next("sqd sync") // the commits are approved, which is what was asked
		return nil
	}
	return err
}

// pullResult prints the JSON result of profile pull: the commits it shows for approval, the
// commit they lead to, and whether the user approved them (ADR 0042).
func (a *app) pullResult(target string, commits []string, grants []map[string]any, approved, dryRun bool) error {
	if !a.json {
		return nil
	}
	if grants == nil {
		grants = []map[string]any{}
	}
	return a.printer().JSON(a.command, map[string]any{
		"commit": nullable(target), "commits": nonNil(commits), "grants": grants, "approved": approved, "dry_run": dryRun,
	}, nil)
}

// pullProfile brings in the profile's new commits in the eight steps of spec "sqd
// profile pull": a clean tree, a fetch, a check of the new commit before anything changes,
// the commits and their diff, one approval, a fast-forward, and the pinned commit. With
// nothing new upstream it offers the local commits since trusted_commit for approval
// instead, so the hint of profile.not_approved always has an answer (ADR 0029).
//
// A dry run fetches, which moves only the remote-tracking refs, and shows the commits; it
// approves nothing and leaves the branch where it is. It reports whether the user approved
// commits, and holds the state lock only until then: sync takes it itself.
func (a *app) pullProfile(ctx context.Context, dryRun bool) (bool, error) {
	r, err := a.profileRepo()
	if err != nil {
		return false, err
	}
	if !dryRun {
		release, err := state.Lock(r.dirs.State, lockWait)
		if err != nil {
			return false, err
		}
		defer release()
	}
	p := a.printer()
	status, err := gitOut(ctx, r.dir, "status", "--porcelain", "--untracked-files=normal")
	if err != nil {
		return false, err
	}
	dir := shellWord(p.Path(r.dir))
	if strings.TrimSpace(status) != "" {
		return false, msg.New("profile.dirty", map[string]string{"dir": dir})
	}
	remote := remoteOf(ctx, r.dir)
	head := gitHead(ctx, r.dir)
	target := head
	if _, err := gitOut(ctx, r.dir, "remote", "get-url", "--", remote); err != nil {
		// A profile kept only on this machine has nothing to fetch, but its own commits still
		// need an approval: the hint of profile.not_approved must work without a remote.
		if head == "" || approved(ctx, r.dir, r.cfg.TrustedCommit, head) {
			return false, msg.New("profile.no_remote", map[string]string{"dir": dir, "url": "<git-url>"})
		}
	} else {
		done := a.printer().Progress(msg.Text("pull.progress", map[string]string{"remote": remote}))
		err := a.gitTerm(ctx, r.dir, "fetch", "--quiet", "--no-recurse-submodules", "--", remote)
		done()
		if err != nil {
			return false, err
		}
		upstream, err := gitOut(ctx, r.dir, "rev-parse", "--verify", "--quiet", "@{upstream}^{commit}")
		if err != nil {
			branch, _ := gitOut(ctx, r.dir, "symbolic-ref", "--quiet", "--short", "HEAD")
			return false, msg.New("profile.no_upstream", map[string]string{
				"branch": orNone(strings.TrimSpace(branch), "HEAD"), "remote": remote, "dir": dir,
			})
		}
		target = strings.TrimSpace(upstream)
	}
	switch {
	case target == head || isAncestor(ctx, r.dir, target, head):
		target = head // nothing new upstream; head may hold commits not approved yet
	case !isAncestor(ctx, r.dir, head, target):
		// Commits on both sides of the trusted commit are a divergence, such as account add
		// committed on two machines; only an upstream that lost the trusted commit is a
		// rewrite (ADR 0030).
		if trusted := r.cfg.TrustedCommit; trusted != "" && isAncestor(ctx, r.dir, trusted, target) {
			return false, msg.New("profile.diverged", map[string]string{"remote": remote, "dir": dir})
		}
		return false, msg.New("profile.history_rewritten", nil)
	}
	// What is shown starts at the last approval, also on a history rewritten since, and at nothing
	// when git no longer has that commit: a HEAD nobody approved is never skipped (ADR 0089).
	trusted, base := r.cfg.TrustedCommit, ""
	switch {
	case approved(ctx, r.dir, trusted, target):
		base = head // all of it was approved already
	case trusted != "" && commitExists(ctx, r.dir, trusted):
		base = trusted
	}
	commits, err := newCommits(ctx, r.dir, base, target)
	if err != nil {
		return false, err
	}
	if len(commits) == 0 || target == head && approved(ctx, r.dir, r.cfg.TrustedCommit, head) {
		p.Line(msg.Text("profile.current", nil))
		return false, a.pullResult(target, nil, nil, false, dryRun)
	}
	if err := checkCommit(ctx, r, target, commits); err != nil {
		var invalid *profile.ValidationError
		if target != head && errors.As(err, &invalid) {
			p.WarnLine(msg.Text("profile.incoming_invalid", map[string]string{"commit": target[:12]}))
		}
		return false, err
	}
	if err := a.showPull(ctx, r.dir, base, target, commits); err != nil {
		return false, err
	}
	grants := []map[string]any{}
	if next := profileAt(ctx, r.dir, target, r.home); next != nil {
		grants = a.sayGrants(profileAt(ctx, r.dir, base, r.home), next)
	}
	if dryRun {
		p.Line(msg.Text("apply.dry_run", nil))
		return false, a.pullResult(target, commits, grants, false, true)
	}
	count := strconv.Itoa(len(commits))
	question := msg.Text("profile.confirm_local", map[string]string{"count": count})
	if target != head {
		url, _ := gitOut(ctx, r.dir, "remote", "get-url", "--", remote)
		question = msg.Text("profile.confirm", map[string]string{"count": count, "remote": redactURL(strings.TrimSpace(url))})
	}
	ok, err := p.Confirm(question, false)
	if err != nil {
		return false, err
	}
	if !ok {
		return false, ui.ErrDeclined
	}
	if target != head {
		// A fast-forward to the commit just checked: a ref that moved since cannot slip in.
		if _, err := gitOut(ctx, r.dir, "merge", "--ff-only", "--quiet", "--no-verify", target); err != nil {
			return false, err
		}
	}
	if err := config.Set(r.configPath, config.Key{Name: "trusted_commit", Value: target}); err != nil {
		return false, err
	}
	p.Line(msg.Text("profile.pulled", map[string]string{"commit": target[:12]}))
	return true, a.pullResult(target, commits, grants, true, false)
}

func commitExists(ctx context.Context, dir, commit string) bool {
	_, err := gitOut(ctx, dir, "cat-file", "-e", commit+"^{commit}")
	return err == nil
}

// approved reports whether commit is trusted, the commit the user approved last, or one
// before it.
func approved(ctx context.Context, dir, trusted, commit string) bool {
	return trusted != "" && commit != "" && isAncestor(ctx, dir, commit, trusted)
}

// checkCommit validates the profile at commit in memory, with the files of that commit,
// and when config.toml asks for it, the signature of every new commit.
func checkCommit(ctx context.Context, r profileRepo, commit string, commits []string) error {
	files, err := gitTree(ctx, r.dir, commit)
	if err != nil {
		return err
	}
	data, err := gitOut(ctx, r.dir, "cat-file", "blob", commit+":squadrn.toml")
	if err != nil {
		data = "" // a missing squadrn.toml fails the schema rule, with the others
	}
	if _, err := profile.Parse([]byte(data), r.home, files); err != nil {
		return err
	}
	if !r.cfg.RequireSigned {
		return nil
	}
	for _, c := range commits {
		if _, err := gitOut(ctx, r.dir, "verify-commit", c); err != nil {
			return msg.New("profile.unsigned", map[string]string{"commit": c[:12], "dir": shellWord(r.dir)})
		}
	}
	return nil
}

// showPull prints the commits since head, their authors and the full diff; with no head, all there is.
func (a *app) showPull(ctx context.Context, dir, head, upstream string, commits []string) error {
	p := a.printer()
	log, err := gitOut(ctx, dir, "log", "--format=%h %s", commitRange(head, upstream))
	if err != nil {
		return err
	}
	authors, err := gitOut(ctx, dir, "log", "--format=%an <%ae>", commitRange(head, upstream))
	if err != nil {
		return err
	}
	if head == "" { // the empty tree, in the repository's own hash
		if head, err = gitOut(ctx, dir, "hash-object", "-t", "tree", os.DevNull); err != nil {
			return err
		}
		head = strings.TrimSpace(head)
	}
	diff, err := gitOut(ctx, dir, "diff", "--no-ext-diff", "--no-textconv", "--no-color", head, upstream)
	if err != nil {
		return err
	}
	p.Line(msg.Text("profile.commits", map[string]string{"count": strconv.Itoa(len(commits))}))
	for _, line := range lines(log) {
		p.Line("  " + line)
	}
	names := lines(authors)
	slices.Sort(names)
	p.Line(msg.Text("profile.authors", map[string]string{"authors": strings.Join(slices.Compact(names), ", ")}))
	p.Line(msg.Text("profile.diff", nil))
	for _, line := range lines(diff) {
		p.Line(line)
	}
	return nil
}

// remoteOf is the remote the current branch tracks, origin when it names none.
func remoteOf(ctx context.Context, dir string) string {
	branch, err := gitOut(ctx, dir, "symbolic-ref", "--quiet", "--short", "HEAD")
	if err == nil {
		if remote, err := gitOut(ctx, dir, "config", "--get", "branch."+strings.TrimSpace(branch)+".remote"); err == nil {
			if r := strings.TrimSpace(remote); r != "" && r != "." {
				return r
			}
		}
	}
	return "origin"
}

func isAncestor(ctx context.Context, dir, a, b string) bool {
	_, err := gitOut(ctx, dir, "merge-base", "--is-ancestor", a, b)
	return err == nil
}

// commitRange is every commit of upstream that head does not have, or with no head all of them.
func commitRange(head, upstream string) string {
	if head == "" {
		return upstream
	}
	return head + ".." + upstream
}

// newCommits lists the commits of upstream that head does not have, oldest first.
func newCommits(ctx context.Context, dir, head, upstream string) ([]string, error) {
	out, err := gitOut(ctx, dir, "rev-list", "--reverse", commitRange(head, upstream))
	if err != nil {
		return nil, err
	}
	return lines(out), nil
}

func lines(s string) []string {
	s = strings.TrimRight(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func (a *app) newProfileStatusCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "status",
		Short:   msg.Text("help.profile.status.short", nil),
		Example: msg.Text("help.profile.status.examples", nil),
		Args:    unknownCommand,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return a.runProfileStatus(cmd.Context())
		},
	}
	a.jsonFlag(cmd)
	return cmd
}

// runProfileStatus shows the profile's repository without the network: where it is, what
// it tracks, the commit the user approved and the commits since, and whether it is clean.
func (a *app) runProfileStatus(ctx context.Context) error {
	r, err := a.profileRepo()
	if err != nil {
		return err
	}
	if _, err := os.Stat(r.path); err != nil {
		return msg.New("profile.not_found", map[string]string{"path": r.path})
	}
	head := gitHead(ctx, r.dir)
	branch, _ := gitOut(ctx, r.dir, "symbolic-ref", "--quiet", "--short", "HEAD")
	rawURL, _ := gitOut(ctx, r.dir, "remote", "get-url", "--", remoteOf(ctx, r.dir))
	url := redactURL(strings.TrimSpace(rawURL))
	status, err := gitOut(ctx, r.dir, "status", "--porcelain", "--untracked-files=normal")
	if err != nil {
		return err
	}
	clean := strings.TrimSpace(status) == ""
	var untrusted any
	if r.cfg.TrustedCommit != "" && head != "" {
		if out, err := gitOut(ctx, r.dir, "rev-list", "--count", r.cfg.TrustedCommit+"..HEAD"); err == nil {
			n, _ := strconv.Atoi(strings.TrimSpace(out))
			untrusted = n
		}
	}
	p := a.printer()
	if a.json {
		return p.JSON(a.command, map[string]any{
			"dir": r.dir, "remote": nullable(strings.TrimSpace(url)), "branch": nullable(strings.TrimSpace(branch)),
			"trusted_commit": nullable(r.cfg.TrustedCommit), "head": nullable(head),
			"clean": clean, "untrusted_commits": untrusted,
		}, nil)
	}
	none := msg.Text("field.none", nil)
	state := msg.Text("profile.state.clean", nil)
	if !clean {
		state = msg.Text("profile.state.dirty", nil)
	}
	if n, ok := untrusted.(int); ok && n > 0 {
		state += ", " + msg.Text("profile.state.untrusted", map[string]string{"count": strconv.Itoa(n)})
	}
	row := func(label, value string) []string { return []string{label, orNone(value, none)} }
	p.Table(row(msg.Text("field.profile", nil), p.Path(r.dir)), [][]string{
		row(msg.Text("field.remote", nil), strings.TrimSpace(url)),
		row(msg.Text("field.branch", nil), strings.TrimSpace(branch)),
		row(msg.Text("field.trusted", nil), short(r.cfg.TrustedCommit)),
		row(msg.Text("field.head", nil), short(head)),
		row(msg.Text("field.state", nil), state),
	})
	return nil
}

// short is the 7-character form of a commit Git shows by default.
func short(commit string) string {
	if len(commit) > 7 {
		return commit[:7]
	}
	return commit
}

func (a *app) newProfilePathCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "path",
		Short:   msg.Text("help.profile.path.short", nil),
		Example: msg.Text("help.profile.path.examples", nil),
		Args:    unknownCommand,
		RunE: func(*cobra.Command, []string) error {
			r, err := a.profileRepo()
			if err != nil {
				return err
			}
			if a.json {
				return a.printer().JSON(a.command, map[string]any{"path": r.dir}, nil)
			}
			// The plain folder, not ~/..., so cd "$(sqd profile path)" works.
			_, err = fmt.Fprintln(a.stdout, r.dir)
			return stdoutErr(err)
		},
	}
	a.jsonFlag(cmd)
	return cmd
}
