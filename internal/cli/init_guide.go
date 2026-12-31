package cli

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hoangthaininh/squadrn-cli/internal/agent/claude"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/ui"
	"github.com/hoangthaininh/squadrn-cli/internal/workspace"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// defaultAccountName is what the guide offers for a person's first Claude account.
const defaultAccountName = "personal"

// initGuide takes a person on a terminal from a fresh profile to a first session (ADR
// 0044): an account of the first agent in installed when the profile has none, the current
// folder as a workspace, sync, then the sign-ins sync found missing. Each step is a question
// with the usual command behind it, so the guide never does what a command would not; answering
// no ends it with the next steps that remain. next is what init would print without the guide.
func (a *app) initGuide(cmd *cobra.Command, prof *profile.Profile, installed []profile.Agent, next []string) error { //nolint:gocyclo // one question after the other
	// A push of a seeded profile stays the user's to run, whatever the guide does after it.
	for _, s := range next {
		if strings.HasPrefix(s, "git -C ") {
			a.guideSteps = append(a.guideSteps, s)
		}
	}
	p := a.printer()
	root := cmd.Root()
	sub := func(path string) *cobra.Command {
		c := findCommand(root, path)
		c.SetContext(cmd.Context())
		return c
	}
	stop := func(steps []string) error {
		if a.newShell {
			p.Line(msg.Text("init.new_shell", nil))
		}
		all := slices.Clone(a.guideSteps)
		for _, s := range steps {
			if !slices.Contains(all, s) {
				all = append(all, s)
			}
		}
		p.NextSteps(all)
		return nil
	}
	var adopt *string // the account that becomes the user's own ~/.claude (ADR 0079)
	adopts, offered := false, false
	if len(prof.Accounts) == 0 { // then an agent is installed: init stops before the guide without one
		ag := installed[0]
		ok, err := a.offerAdopt(cmd.Context(), profile.Account{Name: defaultAccountName, Agent: profile.AgentClaude, Auth: profile.AuthSubscription}, msg.Text("guide.adopt", nil), true)
		if err != nil {
			return err
		}
		adopts, offered = ok, true
		if !adopts {
			ok, err := p.Confirm(msg.Text("guide.add_account", map[string]string{"agent": textsOf(ag).Short}), true)
			if err != nil || !ok {
				return orStop(err, stop, next)
			}
		}
		name, err := a.askName(msg.Text("guide.account_name", map[string]string{"name": defaultAccountName}), defaultAccountName)
		if err != nil {
			return err
		}
		if adopts {
			adopt = &name
		}
		own := false
		if home, err := xdg.Home(a.getenv); err == nil && !adopts && ag == profile.AgentClaude {
			if parts := claude.OwnSetup(home); len(parts) > 0 {
				if own, err = p.Confirm(msg.Text("guide.own_setup", map[string]string{"parts": strings.Join(parts, ", ")}), false); err != nil {
					return err
				}
			}
		}
		if err := a.runAccountAdd(sub("account add"), ag, name,
			accountAddOptions{guided: true, ownSetup: own, adopt: adopts}); err != nil {
			return err
		}
	}
	m, err := a.profileFolder()
	if err != nil {
		return err
	}
	if acct, ok := adoptCandidate(m); ok && !offered {
		// Not the default here: in a shared profile this may be a client's account.
		if adopts, err = a.offerAdopt(cmd.Context(), acct, msg.Text("guide.adopt_account", map[string]string{"account": acct.Name}), false); err != nil {
			return err
		}
		if adopts {
			adopt = &acct.Name
		}
	}
	if dir, name, acct, ok := a.guideWorkspace(m.Profile, installed); ok {
		ok, err := p.Confirm(msg.Text("guide.add_workspace", map[string]string{"dir": p.Path(dir), "account": acct.Name}), true)
		if err != nil {
			return err
		}
		if ok {
			if name, err = a.askWorkspaceName(m.Profile, name); err != nil {
				return err
			}
			o := workspaceAddOptions{dir: dir, accounts: map[profile.Agent]string{acct.Agent: acct.Name}, guided: true}
			if adopts { // what this Claude Code did so far, with less around it (ADR 0080)
				o.safety = profile.SafetyBasic
			}
			if err := a.runWorkspaceAdd(sub("workspace add"), name, o); err != nil {
				return err
			}
		}
	}
	if m, err = a.profileFolder(); err != nil {
		return err
	}
	if len(m.Profile.Workspaces) == 0 {
		return stop([]string{"sqd workspace add <name>", "sqd sync"})
	}
	var signedOut []string
	if err := a.runSync(sub("sync"), syncOptions{signedOut: &signedOut, adopt: adopt}); err != nil {
		return orStop(err, stop, []string{"sqd sync"})
	}
	for _, name := range signedOut {
		ok, err := p.Confirm(msg.Text("guide.login", map[string]string{"account": name}), true)
		if err != nil {
			return err
		}
		if !ok {
			return stop(loginSteps(signedOut[slices.Index(signedOut, name):]))
		}
		if err := a.runAccountLogin(sub("account login"), name); err != nil {
			return err
		}
	}
	return stop([]string{a.firstSession(m.Profile, installed)})
}

// offerAdopt asks whether acct should be the user's own ~/.claude, when this machine has a Claude
// Code signed in there. It says nothing otherwise: account adopt tells why.
func (a *app) offerAdopt(ctx context.Context, acct profile.Account, question string, dflt bool) (bool, error) {
	m, err := a.profileFolder()
	if err != nil || m.Adopted != "" || a.adoptProblem(ctx, m, acct) != nil {
		return false, nil //nolint:nilerr // no offer
	}
	return a.printer().Confirm(question, dflt)
}

// adoptCandidate is the one account of the profile that may be the user's own ~/.claude; false
// when there is none, or a choice, or one is already.
func adoptCandidate(m workspace.Machine) (profile.Account, bool) {
	var found []profile.Account
	for _, name := range sortedKeys(m.Profile.Accounts) {
		if acct := m.Profile.Accounts[name]; workspace.Adoptable(acct) {
			found = append(found, acct)
		}
	}
	if m.Adopted != "" || len(found) != 1 {
		return profile.Account{}, false
	}
	return found[0], true
}

// orStop turns a "no" to one of the guide's questions into its next steps; any other error
// stops init as it would stop the command.
func orStop(err error, stop func([]string) error, steps []string) error {
	if err == nil || errors.Is(err, ui.ErrDeclined) {
		return stop(steps)
	}
	return err
}

func loginSteps(names []string) []string {
	steps := make([]string, 0, len(names))
	for _, name := range names {
		steps = append(steps, "sqd account login "+name)
	}
	return steps
}

// askName asks for an account or workspace name until it is valid; Enter takes def when
// there is one.
func (a *app) askName(question, def string) (string, error) {
	p := a.printer()
	for {
		answer, err := p.Ask(question)
		if err != nil {
			return "", err
		}
		if answer == "" {
			answer = def
		}
		if profile.ValidName(answer) {
			return answer, nil
		}
		if answer != "" {
			p.WarnLine(msg.Text("usage.invalid_name", map[string]string{"name": answer}) + ": " + msg.Text("usage.why_name", nil))
		}
	}
}

// askWorkspaceName asks for the new workspace's name, Enter taking the one made from the
// folder when it is valid and free; a name the profile has is asked again.
func (a *app) askWorkspaceName(prof *profile.Profile, suggested string) (string, error) {
	if _, taken := prof.Workspaces[suggested]; taken || !profile.ValidName(suggested) {
		suggested = ""
	}
	question := msg.Text("guide.workspace_name", nil)
	if suggested != "" {
		question = msg.Text("guide.workspace_name_default", map[string]string{"name": suggested})
	}
	for {
		name, err := a.askName(question, suggested)
		if err != nil {
			return "", err
		}
		if _, taken := prof.Workspaces[name]; !taken {
			return name, nil
		}
		a.printer().WarnLine(msg.Text("guide.workspace_taken", map[string]string{"name": name}))
	}
}

// guideWorkspace is the workspace the guide offers: the current folder, named after it,
// for the only account of the first installed agent the profile has one for. It offers none from
// the home folder or the filesystem root, which hold far more than one project, from a folder a
// workspace has already, or when the account to use would be a choice.
func (a *app) guideWorkspace(prof *profile.Profile, installed []profile.Agent) (dir, name string, account profile.Account, ok bool) {
	if len(installed) == 0 { // a cloned profile, set up before its agents
		installed = profile.Agents()
	}
	var accounts []string
	for _, ag := range installed {
		if accounts = accountNames(prof, ag); len(accounts) > 0 {
			break
		}
	}
	if len(accounts) != 1 {
		return "", "", account, false
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "", "", account, false
	}
	home, _ := xdg.Home(a.getenv)
	if cwd == home || filepath.Dir(cwd) == cwd {
		return "", "", account, false
	}
	if _, in := prof.WorkspaceFor(cwd); in {
		return "", "", account, false
	}
	return cwd, folderName(filepath.Base(cwd)), prof.Accounts[accounts[0]], true
}

var notNameChars = regexp.MustCompile(`[^a-z0-9]+`)

// folderName makes a workspace name from a folder name: lowercase, every run of other
// characters a hyphen, at most 32 characters. The result may still be invalid, such as a
// single letter; the guide then asks.
func folderName(base string) string {
	name := strings.Trim(notNameChars.ReplaceAllString(strings.ToLower(base), "-"), "-")
	if len(name) > 32 {
		name = strings.TrimRight(name[:32], "-")
	}
	return name
}

// firstSession is the command that opens the first session, with an installed agent of the
// workspace: here when the current folder is in one, else in the folder of the first workspace.
// Without such an agent it is how to install one.
func (a *app) firstSession(prof *profile.Profile, installed []profile.Agent) string {
	command := func(ws profile.Workspace) (string, bool) {
		for _, ag := range installed {
			if ws.Default(ag) != "" {
				return string(ag), true
			}
		}
		for _, ag := range profile.Agents() {
			if ws.Default(ag) != "" {
				return installStep(string(ag)), false
			}
		}
		return "sqd doctor", false // no workspace is without an agent
	}
	if cwd, err := os.Getwd(); err == nil {
		if ws, in := prof.WorkspaceFor(cwd); in {
			step, _ := command(ws)
			return step
		}
	}
	first := prof.Workspaces[slices.Min(slices.Collect(maps.Keys(prof.Workspaces)))]
	step, session := command(first)
	if !session {
		return step
	}
	return "cd " + shellWord(a.printer().Path(first.Dir)) + " && " + step
}
