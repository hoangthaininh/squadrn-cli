package cli

import (
	"context"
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
	cmd := &cobra.Command{
		Use:     "pull",
		Short:   msg.Text("help.profile.pull.short", nil),
		Example: msg.Text("help.profile.pull.examples", nil),
		Args:    unknownCommand,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return a.runProfilePull(cmd.Context())
		},
	}
	f := cmd.Flags()
	f.BoolVarP(&a.yes, "yes", "y", false, msg.Text("help.flag.yes", nil))
	f.BoolVarP(&a.quiet, "quiet", "q", false, msg.Text("help.flag.quiet", nil))
	return cmd
}

// runProfilePull brings in the profile's new commits in the eight steps of spec "sqd
// profile pull": a clean tree, a fetch, a check of the new commit before anything changes,
// the commits and their diff, one approval, a fast-forward, and the pinned commit.
func (a *app) runProfilePull(ctx context.Context) error {
	r, err := a.profileRepo()
	if err != nil {
		return err
	}
	release, err := state.Lock(r.dirs.State, lockWait)
	if err != nil {
		return err
	}
	defer release()
	p := a.printer()
	status, err := gitOut(ctx, r.dir, "status", "--porcelain", "--untracked-files=normal")
	if err != nil {
		return err
	}
	if strings.TrimSpace(status) != "" {
		return msg.New("profile.dirty", map[string]string{"dir": shellWord(p.Path(r.dir))})
	}
	remote := remoteOf(ctx, r.dir)
	if err := a.gitTerm(ctx, r.dir, "fetch", "--quiet", "--no-recurse-submodules", "--", remote); err != nil {
		return err
	}
	head := gitHead(ctx, r.dir)
	upstream, err := gitOut(ctx, r.dir, "rev-parse", "--verify", "@{upstream}^{commit}")
	if err != nil {
		return err
	}
	upstream = strings.TrimSpace(upstream)
	if upstream == head || isAncestor(ctx, r.dir, upstream, head) {
		p.Line(msg.Text("profile.current", nil))
		return nil
	}
	if !isAncestor(ctx, r.dir, head, upstream) {
		return msg.New("profile.history_rewritten", nil)
	}
	commits, err := newCommits(ctx, r.dir, head, upstream)
	if err != nil {
		return err
	}
	if err := checkCommit(ctx, r, upstream, commits); err != nil {
		return err
	}
	if err := a.showPull(ctx, r.dir, head, upstream, commits); err != nil {
		return err
	}
	url, _ := gitOut(ctx, r.dir, "remote", "get-url", "--", remote)
	ok, err := p.Confirm(msg.Text("profile.confirm", map[string]string{
		"count": strconv.Itoa(len(commits)), "remote": strings.TrimSpace(url),
	}), false)
	if err != nil {
		return err
	}
	if !ok {
		p.Cancelled()
		return nil
	}
	// A fast-forward to the commit just checked: a ref that moved since cannot slip in.
	if _, err := gitOut(ctx, r.dir, "merge", "--ff-only", "--quiet", "--no-verify", upstream); err != nil {
		return err
	}
	if err := config.Set(r.configPath, config.Key{Name: "trusted_commit", Value: upstream}); err != nil {
		return err
	}
	p.Line(msg.Text("profile.pulled", map[string]string{"commit": upstream[:12]}))
	p.Next("sqd sync --dry-run")
	return nil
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

// showPull prints the new commits, their authors and the full diff.
func (a *app) showPull(ctx context.Context, dir, head, upstream string, commits []string) error {
	p := a.printer()
	log, err := gitOut(ctx, dir, "log", "--format=%h %s", head+".."+upstream)
	if err != nil {
		return err
	}
	authors, err := gitOut(ctx, dir, "log", "--format=%an <%ae>", head+".."+upstream)
	if err != nil {
		return err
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

// newCommits lists the commits of upstream that head does not have, oldest first.
func newCommits(ctx context.Context, dir, head, upstream string) ([]string, error) {
	out, err := gitOut(ctx, dir, "rev-list", "--reverse", head+".."+upstream)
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
	url, _ := gitOut(ctx, r.dir, "remote", "get-url", "--", remoteOf(ctx, r.dir))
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

func short(commit string) string {
	if len(commit) > 12 {
		return commit[:12]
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
			return err
		},
	}
	a.jsonFlag(cmd)
	return cmd
}
