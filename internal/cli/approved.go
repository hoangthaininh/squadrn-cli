package cli

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/hoangthaininh/squadrn-cli/internal/config"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
	"github.com/hoangthaininh/squadrn-cli/internal/workspace"
)

// profileData are the paths of the profile folder whose uncommitted changes sync refuses: what
// a profile holds besides README.md (ADR 0007).
var profileData = []string{workspace.ProfileFile, "AGENTS.md", "policies"}

// approvedProfile is the profile content a person approved, which sync records as the
// snapshot agents and hooks run on (ADR 0037).
type approvedProfile struct {
	data   []byte
	prof   *profile.Profile
	commit string // the approved commit it comes from; "" without a trusted commit
	// instructions is AGENTS.md at that commit, nil when the commit has none; unused when
	// local, where the folder's own AGENTS.md is read.
	instructions []byte
	// local is a profile without a trusted commit (not a Git repository, or one init found
	// with no commit): sync shows what changed since its last snapshot and asks.
	local bool
}

// approvedContent finds what sync may apply. With a trusted commit, HEAD must be that commit
// or one before it, and the profile's files must have no uncommitted change; the content is
// then read from the commit, not from the folder. Without one, the folder's squadrn.toml is
// the content, and sync asks before it is used.
func (a *app) approvedContent(ctx context.Context, r profileRepo) (approvedProfile, error) {
	if r.cfg.TrustedCommit == "" {
		data, err := os.ReadFile(r.path)
		if errors.Is(err, fs.ErrNotExist) {
			return approvedProfile{}, msg.New("profile.not_found", map[string]string{"path": r.path})
		}
		if err != nil {
			return approvedProfile{}, msg.IOError(msg.Text("io.read", nil), r.path, err)
		}
		prof, err := profile.Parse(data, r.home, nil)
		return approvedProfile{data: data, prof: prof, local: true}, err
	}
	if _, err := exec.LookPath("git"); err != nil {
		return approvedProfile{}, gitMissing()
	}
	head := gitHead(ctx, r.dir)
	if !approved(ctx, r.dir, r.cfg.TrustedCommit, head) {
		return approvedProfile{}, a.notApprovedErr(head, r.cfg.TrustedCommit)
	}
	if dirty, err := profileDirty(ctx, r.dir); err != nil {
		return approvedProfile{}, err
	} else if dirty {
		return approvedProfile{}, msg.New("profile.uncommitted", map[string]string{"dir": shellWord(a.printer().Path(r.dir))})
	}
	files, err := gitTree(ctx, r.dir, head)
	if err != nil {
		return approvedProfile{}, err
	}
	src := approvedProfile{commit: head}
	if hasFile(files, workspace.ProfileFile) {
		out, err := gitOut(ctx, r.dir, "cat-file", "blob", head+":"+workspace.ProfileFile)
		if err != nil {
			return approvedProfile{}, err
		}
		src.data = []byte(out)
	}
	if hasFile(files, "AGENTS.md") {
		out, err := gitOut(ctx, r.dir, "cat-file", "blob", head+":AGENTS.md")
		if err != nil {
			return approvedProfile{}, err
		}
		src.instructions = []byte(out)
	}
	src.prof, err = profile.Parse(src.data, r.home, files) // a missing squadrn.toml fails the schema rule
	return src, err
}

func hasFile(files []profile.TreeEntry, path string) bool {
	return slices.ContainsFunc(files, func(f profile.TreeEntry) bool { return f.Path == path })
}

// profileDirty reports whether the profile's files have changes not committed. Untracked
// files do not count: nothing reads one until it is committed.
func profileDirty(ctx context.Context, dir string) (bool, error) {
	args := append([]string{"status", "--porcelain", "--untracked-files=no", "--"}, profileData...)
	out, err := gitOut(ctx, dir, args...)
	return strings.TrimSpace(out) != "", err
}

func (a *app) notApprovedErr(head, trusted string) *msg.Error {
	none := msg.Text("field.none", nil)
	return msg.New("profile.not_approved", map[string]string{"head": orNone(short(head), none), "trusted": orNone(short(trusted), none)})
}

// notApproved is the first profile problem sqd doctor warns about, else nil: HEAD is not a
// commit the user approved (profile.not_approved), the profile's files have uncommitted
// changes (profile.uncommitted), or agents still run on a snapshot older than what is
// approved (profile.not_synced). Without a profile folder or a snapshot there is nothing to
// compare; doctor reports those through the profile it loads.
func (a *app) notApproved(ctx context.Context) *msg.Error {
	r, err := a.profileRepo()
	if err != nil {
		return nil
	}
	snap, synced, err := state.ReadSnapshot(r.dirs.State, r.dir)
	if err != nil {
		synced = false
	}
	if r.cfg.TrustedCommit == "" {
		data, err := os.ReadFile(r.path)
		if err == nil && synced && !bytes.Equal(data, snap.Data) {
			return msg.New("profile.not_synced", nil)
		}
		return nil
	}
	head := gitHead(ctx, r.dir)
	if head == "" {
		return nil // not a repository, or git is missing: doctor reports git itself
	}
	if !approved(ctx, r.dir, r.cfg.TrustedCommit, head) {
		return a.notApprovedErr(head, r.cfg.TrustedCommit)
	}
	if dirty, err := profileDirty(ctx, r.dir); err == nil && dirty {
		return msg.New("profile.uncommitted", map[string]string{"dir": shellWord(a.printer().Path(r.dir))})
	}
	if synced && snap.Commit != head {
		return msg.New("profile.not_synced", nil)
	}
	return nil
}

// writeSnapshot records src as what agents and hooks run on, when it differs from the
// snapshot there is.
func writeSnapshot(stateDir, profileDir string, src approvedProfile) error {
	snap, ok, err := state.ReadSnapshot(stateDir, profileDir)
	if err != nil {
		return err
	}
	if ok && snap.Commit == src.commit && bytes.Equal(snap.Data, src.data) {
		return nil
	}
	return state.WriteSnapshot(stateDir, profileDir, src.data, src.commit)
}

// snapshotChanges are the lines of squadrn.toml a local profile changed since the last
// snapshot, for sync to show before it asks; changed is false when there is a snapshot and
// data is what it holds.
func snapshotChanges(stateDir, profileDir string, data []byte) (diff []string, changed bool, err error) {
	snap, ok, err := state.ReadSnapshot(stateDir, profileDir)
	if err != nil {
		return nil, false, err
	}
	if ok && bytes.Equal(snap.Data, data) {
		return nil, false, nil
	}
	return lineDiff(splitLines(snap.Data), splitLines(data)), true, nil
}

func splitLines(data []byte) []string {
	return lines(strings.ReplaceAll(string(data), "\r\n", "\n"))
}

// maxDiffLines bounds the table lineDiff builds; past it every old line is shown removed and
// every new one added, which is still the whole change.
const maxDiffLines = 4000

// lineDiff lists the lines removed from old ("- ") and added in cur ("+ "), in order, from a
// longest common subsequence of the two.
func lineDiff(old, cur []string) []string {
	if len(old) > maxDiffLines || len(cur) > maxDiffLines {
		var out []string
		for _, l := range old {
			out = append(out, "  - "+l)
		}
		for _, l := range cur {
			out = append(out, "  + "+l)
		}
		return out
	}
	n, m := len(old), len(cur)
	lcs := make([][]int, n+1)
	for i := range lcs {
		lcs[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if old[i] == cur[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	var out []string
	i, j := 0, 0
	for i < n || j < m {
		switch {
		case i < n && j < m && old[i] == cur[j]:
			i++
			j++
		case i < n && (j == m || lcs[i+1][j] >= lcs[i][j+1]):
			out = append(out, "  - "+old[i])
			i++
		default:
			out = append(out, "  + "+cur[j])
			j++
		}
	}
	return out
}

// canCommit is nil when --commit can record a change to the profile in r as an approved
// commit: a Git repository whose HEAD the user approved, with no uncommitted change to
// squadrn.toml that the commit would approve unseen. A repository with no commit yet has
// nothing to approve before it.
func (a *app) canCommit(ctx context.Context, r profileRepo) error {
	if _, err := exec.LookPath("git"); err != nil {
		return gitMissing()
	}
	dir := shellWord(a.printer().Path(r.dir))
	if _, err := gitOut(ctx, r.dir, "rev-parse", "--git-dir"); err != nil {
		return msg.New("profile.not_a_repo", map[string]string{"dir": dir})
	}
	head := gitHead(ctx, r.dir)
	if head == "" {
		return nil
	}
	if !approved(ctx, r.dir, r.cfg.TrustedCommit, head) {
		return a.notApprovedErr(head, r.cfg.TrustedCommit)
	}
	out, err := gitOut(ctx, r.dir, "status", "--porcelain", "--untracked-files=no", "--", workspace.ProfileFile)
	if err != nil {
		return err
	}
	if strings.TrimSpace(out) != "" {
		return msg.New("profile.uncommitted", map[string]string{"dir": dir})
	}
	return nil
}

// offerUncommitted is sync's answer to profile.uncommitted on a profile kept only on this
// machine: on a terminal it shows the changes and, once the user agrees, commits and
// approves them, so sync can go on (ADR 0044). It reports whether it did. A shared profile,
// --yes and scripts keep the error: changes nobody looked at are never approved.
func (a *app) offerUncommitted(ctx context.Context, r profileRepo) (bool, error) {
	p := a.printer()
	if a.yes || !p.Interactive() || hasRemote(ctx, r.dir) {
		return false, nil
	}
	diff, err := gitOut(ctx, r.dir, append([]string{"diff", "--no-color", "--no-ext-diff", "HEAD", "--"}, profileData...)...)
	if err != nil {
		return false, err
	}
	p.Line(msg.Text("profile.uncommitted_changes", map[string]string{"dir": p.Path(r.dir)}))
	for _, line := range lines(diff) {
		p.Line("  " + line)
	}
	ok, err := p.Confirm(msg.Text("profile.commit_changes_confirm", nil), false)
	if err != nil || !ok {
		return false, err
	}
	var tracked []string // a pathspec Git does not track fails the add and the commit
	for _, path := range profileData {
		if _, err := gitOut(ctx, r.dir, "ls-files", "--error-unmatch", "--", path); err == nil {
			tracked = append(tracked, path)
		}
	}
	return true, a.commitPaths(ctx, r, msg.Text("profile.commit_update", nil), tracked, true)
}

// commitProfile commits squadrn.toml alone with message, with the user's Git identity when
// one is set, and pins the new commit as trusted: the user just approved the change by
// answering the append question, so profile pull does not ask about it again (ADR 0037).
func (a *app) commitProfile(ctx context.Context, r profileRepo, message string) error {
	return a.commitPaths(ctx, r, message, []string{workspace.ProfileFile}, false)
}

// commitPaths commits paths with message and pins the commit as trusted. tracked limits it
// to files Git already tracks there, so a stray new file is never approved unseen.
func (a *app) commitPaths(ctx context.Context, r profileRepo, message string, paths []string, tracked bool) error {
	add := []string{"add"}
	if tracked {
		add = append(add, "--update")
	}
	if _, err := gitOut(ctx, r.dir, append(append(add, "--"), paths...)...); err != nil {
		return err
	}
	var args []string
	if !gitIdentity(ctx, r.dir) {
		args = append(args, templateIdentity...)
	}
	args = append(args, "commit", "--quiet", "--no-verify", "-m", message, "--")
	if _, err := gitOut(ctx, r.dir, append(args, paths...)...); err != nil {
		return err
	}
	head := gitHead(ctx, r.dir)
	if err := config.Set(r.configPath, config.Key{Name: "trusted_commit", Value: head}); err != nil {
		return err
	}
	a.printer().Line(msg.Text("profile.committed", map[string]string{"commit": short(head)}))
	return nil
}

// appendCommit decides, before a table is appended, whether account add or workspace add
// commits it: --commit asks for it and fails early when the profile cannot take it;
// otherwise the commit is offered after the append whenever the profile can take it. The
// second result says whether the offer may be made.
func (a *app) appendCommit(ctx context.Context, commit bool) (profileRepo, bool, error) {
	r, err := a.profileRepo()
	if err != nil {
		return r, false, err
	}
	if commit {
		return r, true, a.canCommit(ctx, r)
	}
	return r, a.canCommit(ctx, r) == nil, nil
}

// hasRemote reports whether the profile in dir has a remote to fetch from and push to: a
// profile shared with a team, whose commits are reviewed.
func hasRemote(ctx context.Context, dir string) bool {
	_, err := gitOut(ctx, dir, "remote", "get-url", "--", remoteOf(ctx, dir))
	return err == nil
}

// finishAppend commits the appended table when asked or accepted, then prints the next
// steps: push when there is a remote to share with, or, when nothing was committed in a Git
// profile, the commit and the approval sync will want; then next.
func (a *app) finishAppend(ctx context.Context, job appendJob, r profileRepo, commit, offer bool, message, next string) error {
	p := a.printer()
	remote := hasRemote(ctx, r.dir)
	switch {
	case commit || !offer:
	case !remote:
		// A profile kept only on this machine holds what sqd itself wrote at the user's
		// request: approving it again would be ceremony (ADR 0044).
		commit = true
	case a.yes:
		// A shared profile is committed only on purpose: --yes agrees to the append, and a
		// script that wants the commit, which others will pull, says --commit.
	default:
		ok, err := p.Confirm(msg.Text("profile.commit_confirm", nil), true)
		if err != nil {
			return err
		}
		commit = ok
	}
	dir := shellWord(p.Path(r.dir))
	var steps []string
	switch {
	case commit:
		if err := a.commitProfile(ctx, r, message); err != nil {
			return err
		}
		if remote {
			steps = append(steps, "git -C "+dir+" push")
		}
	case r.cfg.TrustedCommit != "":
		steps = append(steps, "git -C "+dir+" commit -m "+shellWord(message)+" -- "+workspace.ProfileFile, "sqd profile pull")
	}
	steps = append(steps, next)
	if a.json {
		return a.appendResult(job, true, commit, steps)
	}
	if job.asked {
		// init's guide goes on with the next step itself; what only the user can do, such as
		// a push, it prints at the end.
		for _, s := range steps[:len(steps)-1] {
			if !slices.Contains(a.guideSteps, s) {
				a.guideSteps = append(a.guideSteps, s)
			}
		}
		return nil
	}
	p.NextSteps(steps)
	return nil
}
