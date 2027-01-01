package cli

import (
	"context"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/agent/claude"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/secret"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
	"github.com/hoangthaininh/squadrn-cli/internal/ui"
	"github.com/hoangthaininh/squadrn-cli/internal/workspace"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

func (a *app) newAccountCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "account",
		Short:   msg.Text("help.account.short", nil),
		Example: msg.Text("help.account.examples", nil),
		Args:    unknownCommand,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	cmd.AddCommand(a.newAccountListCmd(), a.newAccountShowCmd(), a.newAccountAddCmd(), a.newAccountAdoptCmd(),
		a.newAccountLoginCmd(), a.newAccountTokenCmd(), a.newAccountLogoutCmd(), a.newAccountRemoveCmd(), a.newAccountPurgeCmd())
	return cmd
}

func (a *app) newAccountListCmd() *cobra.Command {
	var status bool
	cmd := &cobra.Command{
		Use:     "list",
		Short:   msg.Text("help.account.list.short", nil),
		Example: msg.Text("help.account.list.examples", nil),
		Args:    unknownCommand,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return a.runAccountList(cmd.Context(), status)
		},
	}
	cmd.Flags().BoolVar(&status, "status", false, msg.Text("help.flag.status", nil))
	a.jsonFlag(cmd)
	return cmd
}

// runAccountList lists the accounts of the profile, whose each one is and the folder it signs in
// from, or with status how each one is signed in, as its agent says (ADR 0064). Without status
// only the agents that know an email are asked, and none for --json (ADR 0084).
func (a *app) runAccountList(ctx context.Context, status bool) error {
	m, err := a.machine()
	if err != nil {
		return err
	}
	p := a.printer()
	names := slices.Sorted(maps.Keys(m.Profile.Accounts))
	ask := names
	if !status {
		ask = slices.DeleteFunc(slices.Clone(names), func(name string) bool {
			acct := m.Profile.Accounts[name]
			return a.json || acct.Agent != profile.AgentClaude || acct.Auth != profile.AuthSubscription
		})
	}
	signIns, err := a.signIns(ctx, m, ask)
	if err != nil {
		return err
	}
	if a.json {
		list := make([]map[string]any, 0, len(names))
		for _, name := range names {
			acct := m.Profile.Accounts[name]
			entry := map[string]any{
				"name": acct.Name, "agent": acct.Agent, "plan": nullable(acct.Plan), "auth": acct.Auth,
				"identity": nullable(acct.Identity), "config_dir": m.Homes().Dir(acct),
			}
			if status {
				entry["status"] = signIns[name].json()
			}
			list = append(list, entry)
		}
		return p.JSON(a.command, map[string]any{"accounts": list}, nil)
	}
	none := msg.Text("field.none", nil)
	rows := make([][]string, 0, len(names))
	if status {
		for _, name := range names {
			acct, s := m.Profile.Accounts[name], signIns[name]
			rows = append(rows, []string{acct.Name, string(acct.Agent), s.label(acct.Agent), orNone(s.email(acct), none), orNone(s.Plan, none), orNone(s.expires(), none)})
		}
		p.Table([]string{msg.Text("field.name", nil), msg.Text("field.agent", nil), msg.Text("field.signed_in_with", nil), msg.Text("field.email_upper", nil), msg.Text("field.plan", nil), msg.Text("field.expires_upper", nil)}, rows)
		for _, name := range names {
			if s := signIns[name]; s.LoggedIn { // the table says signed out already
				warnSignIn(p, m.Profile.Accounts[name], s)
			}
		}
		a.sayWhoseTokens(m)
		return nil
	}
	for _, name := range names {
		acct := m.Profile.Accounts[name]
		email, s := orNone(signIns[name].email(acct), none), signIns[name]
		if s.known && !s.LoggedIn {
			email = s.label(acct.Agent)
		}
		rows = append(rows, []string{acct.Name, string(acct.Agent), orNone(acct.Plan, none), string(acct.Auth), email, dirCell(p, m, acct)})
	}
	p.Table([]string{msg.Text("field.name", nil), msg.Text("field.agent", nil), msg.Text("field.plan", nil), msg.Text("field.auth", nil), msg.Text("field.email_upper", nil), msg.Text("field.dir", nil)}, rows)
	a.sayWhoseTokens(m)
	return nil
}

// sayWhoseTokens says how to name the person of a token account when the list could not.
func (a *app) sayWhoseTokens(m workspace.Machine) {
	for _, acct := range m.Profile.Accounts {
		if acct.Auth == profile.AuthOAuthToken && acct.Identity == "" {
			a.printer().Line(msg.Text("account.whose_token", nil))
			return
		}
	}
}

// dirCell is the folder of acct in a table, which says when it is the user's own.
func dirCell(p *ui.Printer, m workspace.Machine, acct profile.Account) string {
	dir := p.Path(m.Homes().Dir(acct))
	if m.Homes().Adopts(acct) {
		return msg.Text("account.own_dir", map[string]string{"dir": dir})
	}
	return dir
}

func (a *app) newAccountShowCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "show <name>",
		Short:   msg.Text("help.account.show.short", nil),
		Example: msg.Text("help.account.show.examples", nil),
		Args:    profileAccountArg,
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.runAccountShow(cmd, args[0])
		},
	}
	a.jsonFlag(cmd)
	return cmd
}

// runAccountShow shows one account: what the profile says, then how it is signed in, as its
// agent says, with a warning when the two differ (ADR 0064). The secret is shown as its
// reference, which is not secret; never its value.
func (a *app) runAccountShow(cmd *cobra.Command, name string) error {
	m, err := a.machine()
	if err != nil {
		return err
	}
	acct, err := a.findAccount(cmd, m.Profile, name)
	if err != nil {
		return err
	}
	signIns, err := a.signIns(cmd.Context(), m, []string{name})
	if err != nil {
		return err
	}
	signed := signIns[name]
	var used []string
	for _, wsName := range slices.Sorted(maps.Keys(m.Profile.Workspaces)) {
		ws := m.Profile.Workspaces[wsName]
		if slices.Contains(ws.AccountNames(), name) {
			used = append(used, wsName)
		}
	}
	dir := m.Homes().Dir(acct)
	p := a.printer()
	if a.json {
		return p.JSON(a.command, map[string]any{"account": map[string]any{
			"name": acct.Name, "agent": acct.Agent, "plan": nullable(acct.Plan), "auth": acct.Auth,
			"secret": nullable(string(acct.Secret)), "identity": nullable(acct.Identity),
			"config_dir": dir, "workspaces": nonNil(used), "status": signed.json(),
		}}, nil)
	}
	none := msg.Text("field.none", nil)
	row := func(label, value string) []string { return []string{label, orNone(value, none)} }
	p.Table(row(msg.Text("field.account", nil), acct.Name), [][]string{
		row(msg.Text("field.row.agent", nil), string(acct.Agent)),
		row(msg.Text("field.row.plan", nil), acct.Plan),
		row(msg.Text("field.row.auth", nil), string(acct.Auth)),
		row(msg.Text("field.secret", nil), string(acct.Secret)),
		row(msg.Text("field.identity", nil), acct.Identity),
		row(msg.Text("field.row.dir", nil), dirCell(p, m, acct)),
		row(msg.Text("field.workspaces", nil), strings.Join(used, ", ")),
		row(msg.Text("field.login", nil), signed.summary(acct.Agent)),
		row(msg.Text("field.email", nil), signed.Email),
		row(msg.Text("field.organization", nil), signed.Org),
	})
	warnSignIn(p, acct, signed)
	return nil
}

// findAccount returns the account name of p, the approved profile. One that is only in the
// profile folder, as right after account add, is account.not_synced; any other name is a usage
// error that suggests the nearest one.
func (a *app) findAccount(cmd *cobra.Command, p *profile.Profile, name string) (profile.Account, error) {
	acct, ok := p.Accounts[name]
	if ok {
		return acct, nil
	}
	if folder, err := a.profileFolder(); err == nil {
		if _, added := folder.Profile.Accounts[name]; added {
			return acct, msg.New("account.not_synced", map[string]string{"name": name})
		}
	}
	detail := msg.Text("usage.unknown_account", map[string]string{"name": name})
	return acct, unknownName(cmd, detail, name, slices.Collect(maps.Keys(p.Accounts)), msg.Text("usage.why_account", nil), "sqd account list")
}

type accountAddOptions struct {
	auth, plan, secret string
	secretExpires      string
	dryRun, commit     bool
	ownSetup           bool
	adopt              bool // init's guide makes it the user's own ~/.claude, so it does not start clean
	guided             bool // init's guide asked already: show the table, do not ask again
}

func (a *app) newAccountAddCmd() *cobra.Command {
	var o accountAddOptions
	cmd := &cobra.Command{
		Use:     "add <agent> <name>",
		Short:   msg.Text("help.account.add.short", nil),
		Example: msg.Text("help.account.add.examples", nil),
		Args:    agentAndName,
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.runAccountAdd(cmd, profile.Agent(args[0]), args[1], o)
		},
	}
	f := cmd.Flags()
	f.StringVar(&o.auth, "auth", "", msg.Text("help.flag.auth", nil))
	f.StringVar(&o.plan, "plan", "", msg.Text("help.flag.plan", nil))
	f.StringVar(&o.secret, "secret", "", msg.Text("help.flag.secret", nil))
	f.StringVar(&o.secretExpires, "expires", "", msg.Text("help.flag.expires", nil))
	f.BoolVar(&o.ownSetup, "own-setup", false, msg.Text("help.flag.own_setup", nil))
	f.BoolVar(&o.dryRun, "dry-run", false, msg.Text("help.flag.dry_run", nil))
	f.BoolVar(&o.commit, "commit", false, msg.Text("help.flag.commit", nil))
	f.BoolVarP(&a.yes, "yes", "y", false, msg.Text("help.flag.yes", nil))
	f.BoolVarP(&a.quiet, "quiet", "q", false, msg.Text("help.flag.quiet", nil))
	a.jsonFlag(cmd)
	return cmd
}

// agentAndName takes an agent and a name, the arguments of account add.
func agentAndName(cmd *cobra.Command, args []string) error {
	if len(args) == 0 {
		return usageWhy(cmd, msg.Text("usage.missing_agent", nil), msg.Text("usage.why_agent", nil))
	}
	if err := checkAgent(cmd, args[0]); err != nil {
		return err
	}
	return oneArg(cmd, args[1:], msg.Text("usage.missing_account", nil), msg.Text("usage.why_account_name", nil))
}

// runAccountAdd appends an [account.<name>] table to the profile (spec "sqd account add"):
// check the flags, refuse a name in use, check that the secret's reference resolves, show
// the table, ask, append through profile.AppendTable, then make the account's folder. A
// Claude plan the profile has no tier table for gets one in the same append (ADR 0027).
// With --commit, or when accepted on a terminal, the change becomes an approved commit
// (ADR 0037).
func (a *app) runAccountAdd(cmd *cobra.Command, ag profile.Agent, name string, o accountAddOptions) error {
	if o.auth == "" {
		o.auth = string(profile.AuthSubscription) // what most people sign in with (ADR 0044)
	}
	acct, err := accountFromFlags(cmd, ag, name, o)
	if err != nil {
		return err
	}
	m, err := a.profileFolder()
	if err != nil {
		return err
	}
	if _, ok := m.Profile.Accounts[name]; ok {
		return msg.New("account.exists", map[string]string{"name": name})
	}
	if name == m.StaleAdoption && workspace.Adoptable(acct) && !o.adopt { // it would be ~/.claude, unasked
		return msg.New("account.adoption_stale", map[string]string{"name": name})
	}
	p := a.printer()
	if acct.Auth.NeedsSecret() {
		if acct.Auth == profile.AuthOAuthToken {
			if err := a.newAccountToken(cmd.Context(), m, acct, o); err != nil {
				return err
			}
		}
		if err := a.checkResolves(cmd.Context(), acct, storeCommand(acct.Secret)); err != nil {
			return err
		}
	}
	path, err := a.profilePath()
	if err != nil {
		return err
	}
	if other := consoleAccount(m.Profile, acct); other != "" {
		p.WarnLine(msg.Text("account.console_shared", map[string]string{"name": name, "other": other}))
	}
	table := accountTable(acct)
	if _, ok := m.Profile.Tiers.Claude[acct.Plan]; ag == profile.AgentClaude && acct.Plan != "" && !ok {
		table += "\n" + profile.TierTable(acct.Plan) // every plan needs its tier table
	}
	if err := profile.CheckAppend(path, table, a.getenv); err != nil {
		return err
	}
	repo, offer, err := a.appendCommit(cmd.Context(), o.commit && !o.dryRun)
	if err != nil {
		return err
	}
	job := appendJob{kind: "account", name: name, path: path, table: table, dryRun: o.dryRun, asked: o.guided}
	if ok, err := a.confirmAppend(job); err != nil || !ok {
		return err
	}
	if err := a.editProfile(func() error { return profile.AppendTable(path, table, a.getenv) }); err != nil {
		return err
	}
	dir := m.Homes().Dir(acct)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return msg.IOError(msg.Text("io.create", nil), dir, err)
	}
	p.Line(msg.Text("account.added", map[string]string{"name": name}))
	if parts := claude.OwnSetup(m.Host.Home); ag == profile.AgentClaude && !acct.OwnSetup && !o.adopt && len(parts) > 0 {
		p.Line(msg.Text("account.clean_start", map[string]string{"parts": strings.Join(parts, ", ")}))
	}
	// The order of the docs: accounts, then the workspaces that use them, sync, login.
	return a.finishAppend(cmd.Context(), job, repo, o.commit, offer,
		msg.Text("profile.commit_account", map[string]string{"name": name}),
		"sqd workspace add <name> --"+string(ag)+" "+name)
}

// accountFromFlags checks the flags of account add before anything is read or written, so a
// mistyped flag is a usage error and never a problem of the profile.
func accountFromFlags(cmd *cobra.Command, ag profile.Agent, name string, o accountAddOptions) (profile.Account, error) {
	acct := profile.Account{Name: name, Agent: ag, Plan: o.plan, Auth: profile.Auth(o.auth), Secret: secret.Ref(o.secret),
		SecretExpires: o.secretExpires, OwnSetup: o.ownSetup}
	switch {
	case !profile.ValidName(name):
		return acct, usageWhy(cmd, msg.Text("usage.invalid_name", map[string]string{"name": name}), msg.Text("usage.why_name", nil))
	case !slices.Contains(profile.AuthNames(), o.auth):
		return acct, unknownValue(cmd, "--auth", o.auth, profile.AuthNames(), msg.Text("usage.why_auth", nil))
	case ag == profile.AgentClaude && o.plan != "" && !profile.ValidPlan(o.plan):
		return acct, unknownValue(cmd, "--plan", o.plan, profile.Plans(), msg.Text("usage.why_plan", nil))
	case ag == profile.AgentClaude && acct.Auth == profile.AuthWIF && o.plan != "api":
		return acct, usageWhy(cmd, msg.Text("usage.wif_plan", nil), msg.Text("usage.why_wif_plan", nil))
	case acct.Auth == profile.AuthOAuthToken && ag != profile.AgentClaude:
		return acct, usageWhy(cmd, msg.Text("usage.oauth_agent", nil), msg.Text("usage.why_oauth", nil))
	case acct.Auth == profile.AuthOAuthToken && o.plan == "api":
		return acct, usageWhy(cmd, msg.Text("usage.oauth_plan", nil), msg.Text("usage.why_oauth", nil))
	case acct.Auth.NeedsSecret() && o.secret == "":
		return acct, usageWhy(cmd, msg.Text("usage.missing_secret", map[string]string{"auth": o.auth}), msg.Text("usage.why_secret", nil))
	case !acct.Auth.NeedsSecret() && o.secret != "":
		return acct, usageWhy(cmd, msg.Text("usage.unexpected_secret", map[string]string{"auth": o.auth}), msg.Text("usage.why_secret", nil))
	case o.ownSetup && ag != profile.AgentClaude:
		return acct, usageWhy(cmd, msg.Text("usage.own_setup_agent", nil), msg.Text("usage.why_own_setup", nil))
	case o.secret != "" && !acct.Secret.Valid():
		return acct, usageWhy(cmd, msg.Text("usage.invalid_secret", map[string]string{"ref": o.secret}), msg.Text("usage.why_secret", nil))
	case acct.Auth == profile.AuthOAuthToken && !profile.LocalSecret(acct.Secret):
		return acct, usageWhy(cmd, msg.Text("usage.secret_network", map[string]string{"ref": o.secret}), msg.Text("usage.why_secret_network", nil))
	case acct.Auth != profile.AuthOAuthToken && o.secretExpires != "":
		return acct, usageWhy(cmd, msg.Text("usage.unexpected_expires", map[string]string{"auth": o.auth}), msg.Text("usage.why_oauth", nil))
	case o.secretExpires != "" && !profile.ValidDay(o.secretExpires):
		return acct, usageWhy(cmd, msg.Text("usage.invalid_expires", map[string]string{"value": o.secretExpires}), msg.Text("usage.why_expires", nil))
	}
	return acct, nil
}

// newAccountToken makes sure an oauth-token account to add has its token: on a terminal the
// user stores it now, else the steps are printed and nothing is added.
func (a *app) newAccountToken(ctx context.Context, m workspace.Machine, acct profile.Account, o accountAddOptions) error {
	there, err := secret.Present(ctx, acct.Secret, a.getenv, m.Host.Home)
	if err != nil || there {
		return nil // checkResolves tells what is wrong
	}
	if a.printer().Interactive() && !a.yes && !o.dryRun && acct.Secret.Backend() != secret.BackendEnv {
		return a.storeToken(ctx, acct)
	}
	again := "sqd account add claude " + acct.Name + " --auth " + o.auth + " --secret " + shellWord(o.secret)
	if o.plan != "" {
		again += " --plan " + o.plan
	}
	if o.secretExpires != "" {
		again += " --expires " + o.secretExpires
	}
	a.tokenSteps(acct, again)
	e := agent.TokenMissing(acct.Name, acct.Secret)
	e.Args["command"] = again
	return e
}

// consoleAccount is another Claude account that signs in to the Claude Console without an
// API key, when acct is one too: Claude Code keeps that sign-in outside the configuration
// folder, so two of them cannot be kept apart (Authentication docs).
func consoleAccount(p *profile.Profile, acct profile.Account) string {
	if !isConsole(acct) {
		return ""
	}
	for _, name := range slices.Sorted(maps.Keys(p.Accounts)) {
		if isConsole(p.Accounts[name]) {
			return name
		}
	}
	return ""
}

// isConsole reports whether acct signs in to the Claude Console: plan api, no API key.
func isConsole(acct profile.Account) bool {
	return acct.Agent == profile.AgentClaude && acct.Plan == "api" && acct.Auth == profile.AuthSubscription
}

// accountTable is the TOML table account add appends, aligned like the spec's samples.
func accountTable(acct profile.Account) string {
	keys := [][2]string{{"agent", string(acct.Agent)}}
	if acct.Plan != "" {
		keys = append(keys, [2]string{"plan", acct.Plan})
	}
	keys = append(keys, [2]string{"auth", string(acct.Auth)})
	if acct.Secret != "" {
		keys = append(keys, [2]string{"secret", string(acct.Secret)})
	}
	if acct.SecretExpires != "" {
		keys = append(keys, [2]string{"secret_expires", acct.SecretExpires})
	}
	table := tomlTable("account."+acct.Name, keys)
	if acct.OwnSetup {
		table += "own_setup = true\n"
	}
	return table
}

// tomlTable writes a table of string keys with the = signs aligned.
func tomlTable(name string, keys [][2]string) string {
	width := 0
	for _, kv := range keys {
		width = max(width, len(kv[0]))
	}
	var b strings.Builder
	b.WriteString("[" + name + "]\n")
	for _, kv := range keys {
		b.WriteString(kv[0] + strings.Repeat(" ", width-len(kv[0])) + " = " + tomlString(kv[1]) + "\n")
	}
	return b.String()
}

// tomlString quotes s as a TOML basic string.
func tomlString(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\t", `\t`)
	return `"` + r.Replace(s) + `"`
}

// appendJob is one table account add or workspace add appends to the profile, for the
// result --json prints (ADR 0042).
type appendJob struct {
	kind, name, path, table string // kind: "account" or "workspace"
	dryRun                  bool
	asked                   bool     // the user agreed already, in init's guide
	removes                 bool     // table is what account remove or workspace remove takes out
	diff                    []string // the lines account token changes, in place of table
}

// appendResult prints the JSON result of an append or a removal: what it would change on a
// dry run, else what it changed, whether it committed it, and the next steps.
func (a *app) appendResult(job appendJob, appended, committed bool, next []string) error {
	did := "appended"
	if job.removes {
		did = "removed"
	}
	data := map[string]any{
		job.kind: job.name, "profile": job.path, "table": job.table,
		did: appended, "committed": committed, "dry_run": job.dryRun, "next": nonNil(next),
	}
	if job.diff != nil {
		delete(data, "table")
		delete(data, did)
		data["diff"], data["edited"] = job.diff, appended
	}
	return a.printer().JSON(a.command, data, nil)
}

// editProfile runs write, which changes squadrn.toml, under the state lock: the check that the
// file is still the one read and the write that follows are then one step to other squadrn
// commands. The question comes before, so nobody waits for an answer.
func (a *app) editProfile(write func() error) error {
	home, err := xdg.Home(a.getenv)
	if err != nil {
		return msg.New("state.no_home", nil)
	}
	release, err := state.Lock(xdg.DirsFor(home, a.getenv).State, lockWait)
	if err != nil {
		return err
	}
	defer release()
	return write()
}

// confirmAppend shows the table to append to the profile at path and asks; it reports
// whether to go on. A dry run shows the table and stops; a no leaves the file as it is.
// Appending changes the user's file, so the default answer is no. The caller has checked
// the table with profile.CheckAppend.
func (a *app) confirmAppend(job appendJob) (bool, error) {
	path, table, dryRun := job.path, job.table, job.dryRun
	p := a.printer()
	p.Line(msg.Text("profile.append", map[string]string{"path": p.Path(path)}))
	for _, line := range strings.Split(strings.TrimSuffix(table, "\n"), "\n") {
		if line != "" {
			line = "  " + line
		}
		p.Line(line)
	}
	if dryRun {
		p.Line(msg.Text("apply.dry_run", nil))
		if a.json {
			return false, a.appendResult(job, false, false, nil)
		}
		return false, nil
	}
	if job.asked {
		return true, nil
	}
	ok, err := p.Confirm(msg.Text("profile.append_confirm", nil), false)
	if err != nil {
		return false, err
	}
	if !ok {
		return false, ui.ErrDeclined
	}
	return true, nil
}

// profilePath is the squadrn.toml this machine uses.
func (a *app) profilePath() (string, error) {
	home, err := xdg.Home(a.getenv)
	if err != nil {
		return "", msg.New("state.no_home", nil)
	}
	return workspace.ProfilePath(xdg.DirsFor(home, a.getenv), home, a.getenv)
}

// shellWord quotes s for a shell when it holds anything but safe characters.
func shellWord(s string) string {
	if s != "" && strings.Trim(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_./~@:+=,") == "" {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
