package doctor

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	toml "github.com/pelletier/go-toml/v2"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/agent/codex"
	"github.com/hoangthaininh/squadrn-cli/internal/compat"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/secret"
	"github.com/hoangthaininh/squadrn-cli/internal/usage"
	"github.com/hoangthaininh/squadrn-cli/internal/workspace"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// expiringWithin is how close the end of a stored login must be for a warning.
const expiringWithin = 7 * 24 * time.Hour

// codeModeMin is the first Claude Code version with Code Mode (spec "Kiểm chứng").
const codeModeMin = "2.1.323"

// wifVars are the variables an account signing in with Workload Identity Federation needs,
// by agent; the last names the token file, which must exist.
var wifVars = map[profile.Agent][]string{
	profile.AgentClaude: {"ANTHROPIC_FEDERATION_RULE_ID", "ANTHROPIC_ORGANIZATION_ID", "ANTHROPIC_SERVICE_ACCOUNT_ID", "ANTHROPIC_IDENTITY_TOKEN_FILE"},
	profile.AgentCodex:  {"OPENAI_FEDERATION_RULE_ID", "OPENAI_IDENTITY_TOKEN_FILE"},
}

// workspaces is the checks of every workspace in scope, by name.
func (r *runner) workspaces(p *probes) []Check {
	var out []Check
	for _, ws := range r.workspacesInScope() {
		scope := msg.Text("doctor.scope.workspace", map[string]string{"name": ws.Name})
		checks := r.folder(scope, ws)
		switch ws.SafetyLevel() { // a choice, not a problem (ADR 0080)
		case profile.SafetyBasic:
			checks = append(checks, line(scope, LevelInfo, "safety", msg.Text("doctor.safety.basic", nil)))
		case profile.SafetyOff:
			checks = append(checks, line(scope, LevelInfo, "safety", msg.Text("doctor.safety.off", nil)))
		}
		for _, a := range profile.Agents() {
			checks = append(checks, r.selection(scope, ws, a)...)
			for i, acct := range poolAccounts(r.d.Machine, ws, a) {
				if i == 0 {
					checks = append(checks, r.account(scope, ws, acct, p)...)
				} else {
					checks = append(checks, warnOnly(r.spare(scope, ws, acct, p))...)
				}
				checks = append(checks, r.refused(scope, acct)...)
			}
		}
		if e := workspace.AdvisorProblem(ws, r.d.Getenv); e != nil {
			checks = append(checks, problem(scope, LevelWarn, string(profile.AgentClaude), e))
		}
		checks = onceNotSynced(checks)
		for i := range checks {
			checks[i].Dir = ws.Dir
		}
		out = append(out, checks...)
	}
	return out
}

// refused warns of an account Claude Code refused when a session used it last (ADR 0086). The sign-in
// of such an account can be fine, so nothing else tells.
func (r *runner) refused(scope string, acct profile.Account) []Check {
	reading, ok, err := usage.NewStore(r.d.Dirs.State).Load(acct.Name)
	if err != nil || !ok || reading.Refused == "" {
		return nil
	}
	e := msg.New("auth.refused", map[string]string{"account": acct.Name, "reason": reading.RefusedWhy()})
	if reading.Refused == usage.RefusedSignIn {
		command := "sqd account login " + acct.Name
		if acct.Auth == profile.AuthOAuthToken {
			command = "sqd account token " + acct.Name
		}
		e = msg.New("auth.sign_in_refused", map[string]string{"account": acct.Name, "command": command})
	}
	return []Check{problem(scope, LevelWarn, string(acct.Agent), e)}
}

// selection warns when the account picked with sqd use for a in ws is no longer in its pool:
// the default runs instead (ADR 0039).
func (r *runner) selection(scope string, ws profile.Workspace, a profile.Agent) []Check {
	picked, valid := r.d.Machine.Selected(ws, a)
	if picked == "" || valid {
		return nil
	}
	dir := xdg.Abbreviate(ws.Dir, r.d.Home)
	return []Check{problem(scope, LevelWarn, string(a), msg.New("workspace.selection_stale", map[string]string{
		"account": picked, "agent": string(a), "workspace": ws.Name,
		"default": orNone(ws.Default(a)), "dir_arg": shellPath(dir),
	}))}
}

// spare is the checks of an account of ws's pool that is not the one in use: that it is set
// up and signed in, so sqd use can switch to it. Its problems are warnings (warnOnly).
func (r *runner) spare(scope string, ws profile.Workspace, acct profile.Account, p *probes) []Check {
	area := string(acct.Agent)
	if err := r.d.Machine.CheckAccountSynced(ws, acct); err != nil {
		return []Check{problem(scope, LevelFail, area, asMsg(err))}
	}
	install := p.installs[acct.Agent]
	if install == nil || errors.Is(install.err, agent.ErrNotInstalled) {
		return nil
	}
	if acct.Auth == profile.AuthWIF {
		return r.wif(scope, area, acct)
	}
	ap := p.accounts[acct.Name]
	out := r.signIn(scope, ws, acct, ap.status)
	if acct.Auth == profile.AuthOAuthToken { // without its token claude does not start
		out = append(out, r.token(scope, acct, ap)...)
	}
	return out
}

// token is the checks of an account that signs in with a token: that the token is there
// and not at its end, and that no login is left in the folder.
func (r *runner) token(scope string, acct profile.Account, ap *accountProbe) []Check {
	var out []Check
	if ap.secret.err == nil && !ap.secret.value {
		out = append(out, problem(scope, LevelFail, string(acct.Agent), agent.TokenMissing(acct.Name, acct.Secret)))
	} else {
		out = secretCheck(scope, acct.Secret, ap.secret)
		if e := agent.TokenProblem(acct, r.d.Now); e != nil {
			out = append(out, problem(scope, LevelWarn, string(acct.Agent), e))
		}
	}
	if ap.stored.err == nil && ap.stored.value {
		out = append(out, problem(scope, LevelWarn, string(acct.Agent), msg.New("auth.stored_login", map[string]string{"account": acct.Name})))
	}
	return out
}

// warnOnly turns the failures of checks into warnings.
func warnOnly(checks []Check) []Check {
	for i := range checks {
		if checks[i].Level == LevelFail {
			checks[i].Level = LevelWarn
		}
	}
	return checks
}

// orNone is s, or the word for no value.
func orNone(s string) string {
	if s == "" {
		return msg.Text("field.none", nil)
	}
	return s
}

// onceNotSynced keeps one workspace.not_synced of a workspace, the first, at the worst level
// of them: each missing file has the same cause and the same fix, sqd sync.
func onceNotSynced(checks []Check) []Check {
	first := -1
	out := checks[:0]
	for _, c := range checks {
		if c.Code != "workspace.not_synced" {
			out = append(out, c)
			continue
		}
		if first < 0 {
			first = len(out)
			out = append(out, c)
			continue
		}
		if c.Level == LevelFail {
			out[first].Level = LevelFail
		}
	}
	return out
}

// folder warns when the workspace's folder is missing on this machine, and when the program
// its gate runs first is not on PATH: the gate then cannot check Claude's work.
func (r *runner) folder(scope string, ws profile.Workspace) []Check {
	var out []Check
	if _, err := os.Stat(ws.Dir); errors.Is(err, fs.ErrNotExist) {
		dir := xdg.Abbreviate(ws.Dir, r.d.Home)
		out = append(out, problem(scope, LevelWarn, "dir", msg.New("workspace.dir_missing", map[string]string{
			"dir": dir, "dir_arg": shellPath(dir), "workspace": ws.Name,
		})))
	}
	if ws.Gate.Command != "" && ws.Default(profile.AgentClaude) != "" && ws.GateBoxed(r.d.GOOS) {
		if _, ok := lookPath("bwrap", r.d.Getenv("PATH")); !ok {
			out = append(out, problem(scope, LevelWarn, "gate", msg.New("workspace.gate_no_sandbox", map[string]string{"workspace": ws.Name})))
		}
	}
	if name := gateProgram(ws.Gate.Command); name != "" && ws.Default(profile.AgentClaude) != "" {
		var found bool
		if strings.Contains(name, "/") {
			// A relative path is relative to the project the session runs in, unknown here.
			found = !filepath.IsAbs(name) || executable(name)
		} else {
			_, found = lookPath(name, r.d.Getenv("PATH"))
		}
		if !found {
			out = append(out, problem(scope, LevelWarn, "gate", msg.New("workspace.gate_missing", map[string]string{
				"command": name, "workspace": ws.Name,
			})))
		}
	}
	return out
}

// gateProgram is the program a gate command starts, its first word, or "" when the command
// starts with something only the shell knows: a variable, a quote, a builtin.
func gateProgram(command string) string {
	fields := strings.Fields(command)
	if len(fields) == 0 {
		return ""
	}
	name := fields[0]
	if strings.ContainsAny(name, "=$'\"`\\(){};|&<>*?~") {
		return ""
	}
	switch name {
	case "cd", "exec", "command", "eval", "test", "[", "true", "false", ":", ".", "source", "set", "export", "if", "for", "while", "case", "!":
		return ""
	}
	return name
}

// executable reports whether path is a regular file someone may run.
func executable(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.Mode().IsRegular() && fi.Mode().Perm()&0o111 != 0
}

// shellPath is a path for a command line: one starting with ~/ keeps the tilde unquoted so
// the shell expands it, and the rest is quoted when it needs to be.
func shellPath(path string) string {
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		return "~/" + shellQuote(rest)
	}
	return shellQuote(path)
}

// shellQuote quotes s for a POSIX shell unless it holds only characters that need none.
func shellQuote(s string) string {
	if s != "" && strings.Trim(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_./@:+=,") == "" {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// account is the checks of one agent's account in ws.
func (r *runner) account(scope string, ws profile.Workspace, acct profile.Account, p *probes) []Check {
	area := string(acct.Agent)
	if err := r.d.Machine.CheckSynced(ws, acct.Agent); err != nil {
		return []Check{problem(scope, LevelFail, area, asMsg(err))}
	}
	install := p.installs[acct.Agent]
	if install == nil || errors.Is(install.err, agent.ErrNotInstalled) {
		return nil // the machine scope reports the missing agent
	}
	if acct.Auth == profile.AuthWIF {
		return r.wif(scope, area, acct)
	}
	ap := p.accounts[acct.Name]
	out := r.signIn(scope, ws, acct, ap.status)
	switch acct.Agent {
	case profile.AgentClaude:
		out = append(out, r.plugin(scope, acct, ap.plugin)...)
		out = append(out, r.launcherCheck(scope, ws, acct, ap.launcher)...)
		out = append(out, r.ideLink(scope, ws, acct)...)
		out = append(out, r.codeMode(scope, ws, install.value.Version)...)
	case profile.AgentCodex:
		out = append(out, r.codexConfig(scope, ws, acct)...)
	}
	switch {
	case acct.Auth == profile.AuthOAuthToken:
		out = append(out, r.token(scope, acct, ap)...)
	case acct.Auth == profile.AuthAPIKey && acct.Secret != "":
		out = append(out, secretCheck(scope, acct.Secret, ap.secret)...)
	}
	return out
}

// signIn compares how the account is signed in with the profile: method, identity, the
// configuration folder the agent reads, the end of the login, and the organization.
func (r *runner) signIn(scope string, ws profile.Workspace, acct profile.Account, res result[agent.AuthStatus]) []Check {
	area := string(acct.Agent)
	command := "claude auth status"
	if acct.Agent == profile.AgentCodex {
		command = "codex login status"
	}
	switch {
	case timedOut(res.err):
		return []Check{problem(scope, LevelWarn, area, r.timeout(command))}
	case res.err != nil:
		return []Check{line(scope, LevelInfo, area, msg.Text("doctor.status.unknown", map[string]string{"command": command}))}
	}
	st := res.value
	var out []Check
	if acct.Agent == profile.AgentClaude && st.ConfigDir != "" && !samePath(st.ConfigDir, r.d.Machine.Homes().Dir(acct)) {
		out = append(out, problem(scope, LevelFail, area, msg.New("auth.wrong_config_dir", map[string]string{
			"actual": xdg.Abbreviate(st.ConfigDir, r.d.Home), "account": acct.Name,
		})))
	}
	if st.Hidden {
		return append(out, line(scope, LevelInfo, area, msg.Text("doctor.status.hidden", map[string]string{"account": acct.Name})))
	}
	if e := agent.SignInProblem(acct, st); e != nil {
		return append(out, problem(scope, LevelFail, area, e))
	}
	okLine := msg.Text("doctor.account", map[string]string{"account": acct.Name, "method": agent.SignInName(acct.Agent, st)})
	if st.Plan != "" {
		okLine = msg.Text("doctor.account_plan", map[string]string{
			"account": acct.Name, "method": agent.SignInName(acct.Agent, st), "plan": st.Plan,
		})
	}
	level := LevelOK
	if st.Unchecked {
		okLine = msg.Text("doctor.account_token", map[string]string{"account": acct.Name})
		level = LevelInfo
	}
	out = append(out, line(scope, level, area, okLine))
	// The plan only picks the tier table; a different one runs the wrong tier models.
	if acct.Plan != "" && acct.Plan != "api" && st.Plan != "" && acct.Plan != st.Plan {
		out = append(out, problem(scope, LevelWarn, area, msg.New("auth.plan_mismatch", map[string]string{
			"account": acct.Name, "actual": st.Plan, "expected": acct.Plan,
		})))
	}
	if !st.Unchecked && !st.Expires.IsZero() && st.Expires.Sub(r.d.Now) < expiringWithin { // token tells the rest
		out = append(out, problem(scope, LevelWarn, area, msg.New("auth.expiring", map[string]string{
			"account": acct.Name, "date": st.Expires.Format(time.DateOnly),
		})))
	}
	if ws.Client != "" && st.Org != "" && !strings.EqualFold(st.Org, ws.Client) {
		org := line(scope, LevelInfo, area, msg.Text("doctor.org", map[string]string{"workspace": ws.Name, "org": st.Org}))
		org.Private = []string{st.Org}
		out = append(out, org)
	}
	return out
}

// plugin checks that Claude Code lists the core plugin for the account.
func (r *runner) plugin(scope string, acct profile.Account, res result[pluginState]) []Check {
	switch {
	case timedOut(res.err):
		return []Check{problem(scope, LevelWarn, "plugin", r.timeout("claude plugin list"))}
	case res.err != nil || !res.value.known:
		return []Check{line(scope, LevelInfo, "plugin", msg.Text("doctor.plugin.unknown", nil))}
	case !res.value.loaded:
		return []Check{problem(scope, LevelFail, "plugin", msg.New("plugin.not_loaded", map[string]string{"account": acct.Name}))}
	}
	return []Check{line(scope, LevelOK, "plugin", msg.Text("doctor.plugin.ok", map[string]string{
		"version": r.d.Version, "path": r.d.Machine.Host.Binary,
	}))}
}

// launcherCheck checks the account's processWrapper and its trial run.
// A missing or unreadable settings.json fails here: it also holds the sandbox, the deny
// rules and claudeMdExcludes, which no other check reads.
func (r *runner) launcherCheck(scope string, ws profile.Workspace, acct profile.Account, res result[launcherState]) []Check {
	fail := func(reason string) []Check {
		return []Check{problem(scope, LevelFail, "launcher", msg.New("launch.wrapper_invalid", map[string]string{"account": acct.Name, "reason": reason}))}
	}
	path := filepath.Join(r.d.Machine.Homes().Dir(acct), "settings.json")
	var syntax *json.SyntaxError
	var kind *json.UnmarshalTypeError
	st := res.value
	switch {
	case errors.Is(res.err, fs.ErrNotExist):
		return []Check{problem(scope, LevelFail, "claude", msg.New("workspace.not_synced", map[string]string{"workspace": ws.Name, "path": xdg.Abbreviate(path, r.d.Home)}))}
	case errors.As(res.err, &syntax), errors.As(res.err, &kind):
		return []Check{problem(scope, LevelFail, "claude", msg.New("config.invalid", map[string]string{
			"path": xdg.Abbreviate(path, r.d.Home), "reason": msg.Text("doctor.json_invalid", nil),
		}))}
	case timedOut(res.err):
		return []Check{problem(scope, LevelWarn, "launcher", r.timeout("squadrn internal launch"))}
	case res.err != nil && !st.ours:
		return []Check{problem(scope, LevelFail, "claude", asMsg(msg.IOError(msg.Text("io.read", nil), path, res.err)))}
	case st.wrapper == "":
		return fail(msg.Text("doctor.launch.unset", nil))
	case !st.ours:
		return fail(msg.Text("doctor.launch.other", map[string]string{"command": st.wrapper}))
	case res.err != nil || st.exit != 0:
		return fail(msg.Text("doctor.launch.exit", map[string]string{"status": strconv.Itoa(st.exit)}))
	}
	return nil
}

// ideLink warns when the account's ide link is missing: without it the IDE extension cannot
// talk to sessions of this account.
func (r *runner) ideLink(scope string, ws profile.Workspace, acct profile.Account) []Check {
	if r.d.Machine.Homes().Adopts(acct) {
		return nil // the link would point at itself
	}
	path := filepath.Join(r.d.Machine.Homes().Dir(acct), "ide")
	if _, err := os.Lstat(path); err == nil {
		return nil
	}
	return []Check{problem(scope, LevelWarn, "ide", msg.New("workspace.not_synced", map[string]string{"workspace": ws.Name, "path": xdg.Abbreviate(path, r.d.Home)}))}
}

// codeMode fails when the workspace turns Code Mode on and Claude Code is too old for it.
func (r *runner) codeMode(scope string, ws profile.Workspace, version string) []Check {
	v, ok := compat.ParseVersion(version)
	floor, _ := compat.ParseVersion(codeModeMin)
	if !ws.Agent.CodeMode || !ok || v.Compare(floor) >= 0 {
		return nil
	}
	return []Check{problem(scope, LevelFail, "claude", msg.New("agent.version_too_old", map[string]string{
		"agent": "claude", "version": version, "min": codeModeMin,
		"feature": msg.Text("doctor.feature.code_mode", nil), "workspace": ws.Name,
	}))}
}

// codexConfig checks that the account's config.toml is valid TOML; Codex refuses to start
// otherwise. The reason never quotes the file, which may hold anything.
func (r *runner) codexConfig(scope string, ws profile.Workspace, acct profile.Account) []Check {
	path := filepath.Join(r.d.Machine.Homes().Dir(acct), "config.toml")
	b, err := os.ReadFile(path) //nolint:gosec // squadrn's own account file
	if errors.Is(err, fs.ErrNotExist) {
		return []Check{problem(scope, LevelWarn, "codex", msg.New("workspace.not_synced", map[string]string{"workspace": ws.Name, "path": xdg.Abbreviate(path, r.d.Home)}))}
	}
	var v map[string]any
	if err != nil || toml.Unmarshal(b, &v) != nil {
		return []Check{problem(scope, LevelFail, "codex", msg.New("config.invalid", map[string]string{
			"path": xdg.Abbreviate(path, r.d.Home), "reason": msg.Text("doctor.toml_invalid", nil),
		}))}
	}
	// Only noted: a machine without a person, such as CI, has nobody to review a hook.
	c := codex.New(r.d.Machine.Homes(), nil, r.d.Machine.Host)
	if n, err := c.HooksToReview(filepath.Dir(path)); err == nil && n > 0 {
		return []Check{line(scope, LevelInfo, "codex", msg.Text("doctor.codex_hooks", map[string]string{"account": acct.Name}))}
	}
	return nil
}

// wif checks the variables Workload Identity Federation needs and its token file.
func (r *runner) wif(scope, area string, acct profile.Account) []Check {
	vars := wifVars[acct.Agent]
	for _, name := range vars {
		if r.d.Getenv(name) == "" {
			return []Check{problem(scope, LevelFail, area, msg.New("auth.wif_incomplete", map[string]string{"account": acct.Name, "name": name}))}
		}
	}
	file := r.d.Getenv(vars[len(vars)-1])
	if _, err := os.Stat(file); err != nil {
		return []Check{problem(scope, LevelFail, area, msg.New("auth.wif_incomplete", map[string]string{
			"account": acct.Name, "name": msg.Text("doctor.wif.file", map[string]string{"path": file}),
		}))}
	}
	return []Check{line(scope, LevelOK, area, msg.Text("doctor.account", map[string]string{
		"account": acct.Name, "method": agent.MethodName(acct.Agent, profile.AuthWIF),
	}))}
}

// secretCheck reports whether the account's secret exists, never its value.
func secretCheck(scope string, ref secret.Ref, res result[bool]) []Check {
	unresolved := msg.New("secret.unresolved", map[string]string{"ref": string(ref), "backend": ref.Backend()})
	switch {
	case errors.Is(res.err, secret.ErrNotChecked):
		return []Check{line(scope, LevelInfo, "secret", msg.Text("doctor.secret.unchecked", map[string]string{"ref": string(ref)}))}
	case res.err != nil:
		return []Check{problemWith(scope, LevelFail, "secret", msg.Text("doctor.secret.failed", map[string]string{"ref": string(ref)}), unresolved)}
	case !res.value:
		return []Check{problemWith(scope, LevelFail, "secret", msg.Text("doctor.secret.missing", map[string]string{"ref": string(ref)}), unresolved)}
	}
	return nil
}
