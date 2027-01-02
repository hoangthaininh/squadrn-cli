package cli

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/secret"
	"github.com/hoangthaininh/squadrn-cli/internal/shim"
	"github.com/hoangthaininh/squadrn-cli/internal/ui"
	ratelimit "github.com/hoangthaininh/squadrn-cli/internal/usage"
	"github.com/hoangthaininh/squadrn-cli/internal/workspace"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

type tokenOptions struct {
	secret, expires string
	identity        string // whose the token is
	dryRun, commit  bool
}

func (a *app) newAccountTokenCmd() *cobra.Command {
	var o tokenOptions
	cmd := &cobra.Command{
		Use:     "token <name>",
		Short:   msg.Text("help.account.token.short", nil),
		Example: msg.Text("help.account.token.examples", nil),
		Args:    profileAccountArg,
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.runAccountToken(cmd, args[0], o)
		},
	}
	f := cmd.Flags()
	f.StringVar(&o.secret, "secret", "", msg.Text("help.flag.token_secret", nil))
	f.StringVar(&o.expires, "expires", "", msg.Text("help.flag.expires", nil))
	f.StringVar(&o.identity, "identity", "", msg.Text("help.flag.identity", nil))
	f.BoolVar(&o.dryRun, "dry-run", false, msg.Text("help.flag.dry_run", nil))
	f.BoolVar(&o.commit, "commit", false, msg.Text("help.flag.commit", nil))
	f.BoolVarP(&a.yes, "yes", "y", false, msg.Text("help.flag.yes", nil))
	f.BoolVarP(&a.quiet, "quiet", "q", false, msg.Text("help.flag.quiet", nil))
	a.jsonFlag(cmd)
	return cmd
}

// runAccountToken makes an account of the profile sign in with a token, or gives one that
// does a new token (ADR 0078). On a terminal it walks through all of it: the owner runs claude
// setup-token, the program of the secret store takes the token from the terminal, squadrn
// changes the account's keys in the profile, and sync applies them. Without one, the token must
// be in the store already, and only the profile changes.
func (a *app) runAccountToken(cmd *cobra.Command, name string, o tokenOptions) error {
	ctx := cmd.Context()
	m, err := a.profileFolder()
	if err != nil {
		return err
	}
	old, err := a.findAccount(cmd, m.Profile, name)
	if err != nil {
		return err
	}
	if m.Homes().Adopts(old) { // it signs in with what ~/.claude holds
		return adopted(name)
	}
	acct, err := tokenAccount(cmd, old, o)
	if err != nil {
		return err
	}
	p := a.printer()
	guided := p.Interactive() && !a.yes && !o.dryRun
	// --identity alone names the person of a token that is there: the token is not touched, nor
	// its store opened (ADR 0085).
	named := o.identity != "" && o.secret == "" && o.expires == "" && old.Auth == profile.AuthOAuthToken
	if guided { // sync follows, so what stops it stops this too, before the owner makes a token
		r, err := a.profileRepo()
		if err != nil {
			return err
		}
		if _, err := a.approvedContent(ctx, r); err != nil {
			return err
		}
	}
	stored := false
	if !o.dryRun && !named {
		if stored, err = a.haveToken(ctx, m, old, acct, guided); err != nil {
			return err
		}
		if err := a.checkResolves(ctx, acct, "sqd account token "+name); err != nil {
			return err
		}
		_ = ratelimit.NewStore(m.Dirs.State).ClearRefused(name) // a cache: the next turn says whether it works
	}
	if o.expires == "" && guided && !named && (stored || acct.SecretExpires == "") {
		if acct.SecretExpires, err = a.askLastDay(stored); err != nil {
			return err
		}
	}
	if o.identity == "" && guided && (stored || acct.Identity == "") {
		if acct.Identity, err = a.askIdentity(ctx, m, old); err != nil {
			return err
		}
	}
	applied := acct == old
	if !applied {
		if applied, err = a.writeToken(cmd, acct, o, guided); err != nil || !guided {
			return err
		}
	} else if a.json {
		return a.appendResult(appendJob{kind: "account", name: name, diff: []string{}, dryRun: o.dryRun}, false, false, nil)
	}
	if o.dryRun {
		p.Line(msg.Text("apply.dry_run", nil))
		return nil
	}
	if named {
		p.Line(msg.Text("token.identity_set", map[string]string{"account": name, "email": acct.Identity}))
		return nil
	}
	p.Line(msg.Text("token.set", map[string]string{"account": name, "ref": string(acct.Secret)}))
	if !applied { // the profile's own approval comes first; what it needs was printed
		return nil
	}
	return a.afterToken(ctx, m, old, acct, guided)
}

// tokenAccount is old as it signs in with a token: at --secret, else where its token is, else
// under its own name in the store of this system.
func tokenAccount(cmd *cobra.Command, old profile.Account, o tokenOptions) (profile.Account, error) {
	acct := old
	acct.Auth = profile.AuthOAuthToken
	switch {
	case o.secret != "":
		acct.Secret = secret.Ref(o.secret)
	case old.Auth == profile.AuthOAuthToken:
	case runtime.GOOS == "darwin":
		acct.Secret = secret.Ref(secret.BackendKeychain + ":squadrn/" + old.Name)
	default:
		acct.Secret = secret.Ref(secret.BackendPass + ":claude/" + old.Name)
	}
	if o.expires != "" {
		acct.SecretExpires = o.expires
	}
	if o.identity != "" {
		if !profile.ValidEmail(o.identity) {
			return acct, usageWhy(cmd, msg.Text("usage.invalid_identity", map[string]string{"value": o.identity}), msg.Text("usage.why_identity", nil))
		}
		acct.Identity = o.identity
	}
	switch {
	case old.Agent != profile.AgentClaude:
		return acct, usageWhy(cmd, msg.Text("usage.oauth_agent", nil), msg.Text("usage.why_oauth", nil))
	case old.Plan == "api":
		return acct, usageWhy(cmd, msg.Text("usage.oauth_plan", nil), msg.Text("usage.why_oauth", nil))
	case old.Auth != profile.AuthSubscription && old.Auth != profile.AuthOAuthToken:
		return acct, usageWhy(cmd, msg.Text("usage.token_auth", map[string]string{"name": old.Name, "auth": string(old.Auth)}), msg.Text("usage.why_token_auth", nil))
	}
	return acct, checkTokenFlags(cmd, acct)
}

// checkTokenFlags checks the reference and the last day of an oauth-token account as flags
// gave them.
func checkTokenFlags(cmd *cobra.Command, acct profile.Account) error {
	switch {
	case !acct.Secret.Valid():
		return usageWhy(cmd, msg.Text("usage.invalid_secret", map[string]string{"ref": string(acct.Secret)}), msg.Text("usage.why_secret", nil))
	case !profile.LocalSecret(acct.Secret):
		return usageWhy(cmd, msg.Text("usage.secret_network", map[string]string{"ref": string(acct.Secret)}), msg.Text("usage.why_secret_network", nil))
	case acct.SecretExpires != "" && !profile.ValidDay(acct.SecretExpires):
		return usageWhy(cmd, msg.Text("usage.invalid_expires", map[string]string{"value": acct.SecretExpires}), msg.Text("usage.why_expires", nil))
	}
	return nil
}

// haveToken makes sure there is a token where acct points, and reports whether a new one was
// stored. One that is there is replaced only when the user says so.
func (a *app) haveToken(ctx context.Context, m workspace.Machine, old, acct profile.Account, guided bool) (bool, error) {
	there, err := secret.Present(ctx, acct.Secret, a.getenv, m.Host.Home)
	if err != nil {
		return false, unresolved(acct.Secret)
	}
	if there && !guided {
		return false, nil
	}
	if there {
		renew := old.Auth == profile.AuthOAuthToken && old.Secret == acct.Secret
		if !renew { // one that is no token is there to be replaced too
			var e *msg.Error
			renew = errors.As(a.checkResolves(ctx, acct, ""), &e) && e.Code == "auth.token_malformed"
		}
		again, err := a.printer().Confirm(msg.Text("token.replace", map[string]string{"ref": string(acct.Secret)}), renew)
		if err != nil || !again {
			return false, err
		}
	}
	if !guided || acct.Secret.Backend() == secret.BackendEnv { // no program sets a variable of the user's shell
		a.tokenSteps(acct, "sqd account token "+acct.Name)
		return false, agent.TokenMissing(acct.Name, acct.Secret)
	}
	return true, a.storeToken(ctx, acct)
}

// storeToken runs the program of the secret store on the user's terminal, where it asks for the
// token itself: the value goes from the terminal to that program and never through squadrn.
func (a *app) storeToken(ctx context.Context, acct profile.Account) error {
	args := storeArgs(acct.Secret)
	if _, err := exec.LookPath(args[0]); err != nil {
		if acct.Secret.Backend() == secret.BackendPass {
			return msg.New("dependency.missing", map[string]string{"name": args[0], "purpose": msg.Text("token.purpose", nil), "install_url": passHomepage})
		}
		return unresolved(acct.Secret)
	}
	p := a.printer()
	p.Line(msg.Text("token.make", nil))
	p.Line(msg.Text("token.whose", map[string]string{"account": acct.Name}))
	p.Line(msg.Text("token.store", map[string]string{"program": args[0], "ref": string(acct.Secret)}))
	p.Line(msg.Text("token.twice", map[string]string{"program": args[0]}))
	h := agent.Host{Environ: os.Environ(), Find: exec.LookPath}
	err := h.Interact(ctx, args[0], args[1:], nil, agent.Terminal{In: a.stdin, Out: a.stdout, Err: a.stderr})
	return agentErr(err, args[0])
}

// passHomepage is where pass is described and downloaded.
const passHomepage = "https://www.passwordstore.org" //nolint:gosec // a web page, not a credential

// storeArgs is the command that stores a secret at ref after asking for it on the terminal; nil
// for a backend without one.
func storeArgs(ref secret.Ref) []string {
	_, loc, _ := strings.Cut(string(ref), ":")
	switch ref.Backend() {
	case secret.BackendPass:
		return []string{"pass", "insert", "-f", loc}
	case secret.BackendKeychain:
		service, item, _ := strings.Cut(loc, "/")
		return []string{"security", "add-generic-password", "-U", "-s", service, "-a", item, "-w"} // -w last: it asks
	}
	return nil
}

// tokenSteps says how the owner of acct makes a token and stores it where the profile points,
// for when squadrn cannot ask; then is the command to go on with.
func (a *app) tokenSteps(acct profile.Account, then string) {
	p := a.printer()
	p.Line(msg.Text("token.steps", map[string]string{"account": acct.Name}))
	p.NextSteps([]string{msg.Text("token.setup", nil), storeCommand(acct.Secret), then})
}

// storeCommand is what the user types to store a secret at ref.
func storeCommand(ref secret.Ref) string {
	if ref.Backend() == secret.BackendEnv {
		_, name, _ := strings.Cut(string(ref), ":")
		return msg.Text("token.set_env", map[string]string{"name": name})
	}
	var words []string
	for _, arg := range storeArgs(ref) {
		words = append(words, shellWord(arg))
	}
	return strings.Join(words, " ")
}

// checkResolves reads the secret of acct once and forgets it. For an oauth-token account it must
// look like a token: a password typed by mistake would be sent as one, and fail with a 401
// that does not say why. fix is the command that puts a token in its place.
func (a *app) checkResolves(ctx context.Context, acct profile.Account, fix string) error {
	ref := acct.Secret
	done := a.printer().Progress(msg.Text("secret.progress", map[string]string{"ref": string(ref)}))
	v, err := resolve(ctx, ref)
	defer v.Wipe()
	done()
	switch {
	case err != nil:
		return unresolved(ref)
	case acct.Auth == profile.AuthOAuthToken:
		return agent.TokenShape(v, ref, fix)
	}
	return nil
}

// askLastDay asks for the last day of the token. One stored just now lasts a year (Claude Code
// docs, Authentication, "Generate a long-lived token"), so Enter takes that; of another one
// nobody but the user knows.
func (a *app) askLastDay(stored bool) (string, error) {
	day, question := "", msg.Text("token.last_day_unknown", nil)
	if stored {
		day = time.Now().AddDate(1, 0, 0).Format(time.DateOnly)
		question = msg.Text("token.last_day", map[string]string{"date": day})
	}
	p := a.printer()
	for {
		answer, err := p.Ask(question)
		switch {
		case err != nil:
			return "", err
		case answer == "":
			return day, nil
		case profile.ValidDay(answer):
			return answer, nil
		}
		p.WarnLine(msg.Text("usage.invalid_expires", map[string]string{"value": answer}))
	}
}

// askIdentity asks whose the token is, since Claude Code does not say (ADR 0085). Enter takes the
// identity of the profile, or else the login the account's folder has, which is likely the same
// person's; with neither it leaves it out.
func (a *app) askIdentity(ctx context.Context, m workspace.Machine, old profile.Account) (string, error) {
	email := old.Identity
	if email == "" {
		email = a.loginEmail(ctx, m, old)
	}
	question := msg.Text("token.whose_unknown", nil)
	if email != "" {
		question = msg.Text("token.whose_email", map[string]string{"email": email})
	}
	p := a.printer()
	for {
		answer, err := p.Ask(question)
		switch {
		case err != nil:
			return "", err
		case answer == "":
			return email, nil
		case answer == "-":
			return "", nil
		case profile.ValidEmail(answer):
			return answer, nil
		}
		p.WarnLine(msg.Text("usage.invalid_identity", map[string]string{"value": answer}))
	}
}

// loginEmail is the email of the claude.ai login in the folder of acct, whatever the profile says
// it signs in with, or "" without one.
func (a *app) loginEmail(ctx context.Context, m workspace.Machine, acct profile.Account) string {
	acct.Auth, acct.Secret = profile.AuthSubscription, ""
	m.Profile = &profile.Profile{Accounts: map[string]profile.Account{acct.Name: acct}}
	found, err := a.signIns(ctx, m, []string{acct.Name})
	if s := found[acct.Name]; err == nil && s.Source == "claude.ai" && profile.ValidEmail(s.Email) {
		return s.Email
	}
	return ""
}

// writeToken changes the keys of acct in the profile the way account add appends a table: it
// shows the change, asks, writes, and commits when asked. Guided, sync follows, and the result
// says whether the change now applies on this machine.
func (a *app) writeToken(cmd *cobra.Command, acct profile.Account, o tokenOptions, guided bool) (bool, error) {
	ctx := cmd.Context()
	path, err := a.profilePath()
	if err != nil {
		return false, err
	}
	plan, err := profile.PlanAccountKeys(path, acct.Name, []profile.Key{
		{Name: "auth", Value: string(acct.Auth)}, {Name: "secret", Value: string(acct.Secret)}, {Name: "secret_expires", Value: acct.SecretExpires},
		{Name: "identity", Value: acct.Identity},
	}, func(p *profile.Profile) { p.Accounts[acct.Name] = acct }, a.getenv)
	var e *msg.Error
	if errors.As(err, &e) && e.Code == "profile.not_editable" {
		e.Args["path"] = a.printer().Path(path)
	}
	if err != nil {
		return false, err
	}
	repo, offer, err := a.appendCommit(ctx, o.commit && !o.dryRun)
	if err != nil {
		return false, err
	}
	p := a.printer()
	job := appendJob{kind: "account", name: acct.Name, path: path, diff: []string{}, dryRun: o.dryRun, asked: guided}
	p.Line(msg.Text("profile.edit", map[string]string{"path": p.Path(path)}))
	diff := lineDiff(splitLines(plan.Old), splitLines(plan.New))
	for _, line := range diff {
		p.Line(strings.TrimRight(line, " "))
		job.diff = append(job.diff, strings.TrimSpace(line))
	}
	if o.dryRun {
		p.Line(msg.Text("apply.dry_run", nil))
		if a.json {
			return false, a.appendResult(job, false, false, nil)
		}
		return false, nil
	}
	ok, err := p.Confirm(msg.Text("profile.edit_confirm", nil), guided)
	if err != nil {
		return false, err
	}
	if !ok {
		return false, ui.ErrDeclined
	}
	if err := a.editProfile(plan.Write); err != nil {
		return false, err
	}
	err = a.finishAppend(ctx, job, repo, o.commit, offer, msg.Text("profile.commit_token", map[string]string{"name": acct.Name}), "sqd sync")
	if err != nil || !guided {
		return false, err
	}
	if slices.Contains(a.guideSteps, "sqd profile pull") { // a shared profile, and the commit was turned down
		p.NextSteps(append(a.guideSteps, "sqd sync"))
		return false, nil
	}
	if len(a.guideSteps) > 0 {
		p.NextSteps(a.guideSteps)
	}
	var signedOut []string // sync says nothing about what comes next: this command does
	err = a.runSync(cmd, syncOptions{signedOut: &signedOut, agreed: diff})
	if errors.Is(err, ui.ErrDeclined) {
		p.Next("sqd sync")
		return false, nil
	}
	return err == nil, err
}

// afterToken ends the background service of the account, which keeps the sign-in it was started
// with, when the user agrees, and says what is left to do.
func (a *app) afterToken(ctx context.Context, m workspace.Machine, old, acct profile.Account, guided bool) error {
	p := a.printer()
	dir := m.Homes().Dir(acct)
	var next []string
	if guided && a.serviceRuns(ctx, m, dir) {
		stop, err := p.Confirm(msg.Text("token.stop_service", map[string]string{"account": acct.Name}), false)
		if err != nil {
			return err
		}
		if stop {
			a.stopSupervisors(ctx, p, []string{dir}, m.Dirs)
		} else {
			next = append(next, msg.Text("token.restart", map[string]string{"account": acct.Name}))
		}
	}
	next = append(next, "sqd run claude --account "+acct.Name)
	if old.Auth == profile.AuthSubscription {
		next = append(next, "sqd account logout "+acct.Name) // once a session runs with the token
	}
	p.NextSteps(next)
	return nil
}

// serviceRuns reports whether a background service of Claude Code runs for the account in dir:
// claude daemon status exits 1 when none does.
func (a *app) serviceRuns(ctx context.Context, m workspace.Machine, dir string) bool {
	claude, err := shim.RealBinary("claude", a.getenv("PATH"), agent.ShimDir(m.Dirs), selfPath())
	if err != nil || claude == "" {
		return false
	}
	h := agent.Host{Environ: os.Environ()}
	_, code, err := h.Probe(ctx, claude, []string{"daemon", "status"}, []agent.EnvVar{agent.Set("CLAUDE_CONFIG_DIR", filepath.Clean(dir))})
	return err == nil && code == 0
}

// warnTokens warns about each oauth-token account of names whose token is not there, ended or
// ends soon, so that sync and use tell it before claude does (ADR 0078). It returns the
// accounts that need a token now.
func (a *app) warnTokens(ctx context.Context, m workspace.Machine, names []string) (need []string) {
	home, err := xdg.Home(a.getenv)
	if a.json || a.quiet || err != nil {
		return nil
	}
	for _, name := range names {
		acct := m.Profile.Accounts[name]
		if acct.Auth != profile.AuthOAuthToken {
			continue
		}
		ctx, cancel := context.WithTimeout(ctx, doctorTimeout)
		there, err := secret.Present(ctx, acct.Secret, a.getenv, home)
		cancel()
		if err == nil && !there {
			a.printer().Warn(agent.TokenMissing(name, acct.Secret))
			need = append(need, name)
		} else if e := agent.TokenProblem(acct, time.Now()); e != nil {
			a.printer().Warn(e)
			if e.Code == "auth.token_ended" {
				need = append(need, name)
			}
		}
	}
	return need
}
