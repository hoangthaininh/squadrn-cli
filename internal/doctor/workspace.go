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
	"github.com/hoangthaininh/squadrn-cli/internal/compat"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/secret"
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
		var checks []Check
		for _, a := range []profile.Agent{profile.AgentClaude, profile.AgentCodex} {
			acct, ok := r.d.Machine.Account(ws, a)
			if !ok {
				continue
			}
			checks = append(checks, r.account(scope, ws, acct, p)...)
		}
		for i := range checks {
			checks[i].Dir = ws.Dir
		}
		out = append(out, checks...)
	}
	return out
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
	if acct.Agent == profile.AgentClaude {
		out = append(out, r.plugin(scope, acct, ap.plugin)...)
		out = append(out, r.launcherCheck(scope, ws, acct, ap.launcher)...)
		out = append(out, r.ideLink(scope, ws, acct)...)
		out = append(out, r.codeMode(scope, ws, install.value.Version)...)
	} else {
		out = append(out, r.codexConfig(scope, ws, acct)...)
	}
	if acct.Auth == profile.AuthAPIKey && acct.Secret != "" {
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
	if acct.Agent == profile.AgentClaude && st.ConfigDir != "" && !samePath(st.ConfigDir, agent.AccountDir(r.d.Dirs, acct)) {
		out = append(out, problem(scope, LevelFail, area, msg.New("auth.wrong_config_dir", map[string]string{
			"actual": xdg.Abbreviate(st.ConfigDir, r.d.Home), "account": acct.Name,
		})))
	}
	if !st.LoggedIn {
		return append(out, problem(scope, LevelFail, area, msg.New("auth.signed_out", map[string]string{"account": acct.Name})))
	}
	if st.Method != acct.Auth {
		actual := string(st.Method)
		if actual == "" {
			actual = msg.Text("doctor.method.other", nil)
		}
		return append(out, problem(scope, LevelFail, area, msg.New("auth.mismatch", map[string]string{
			"account": acct.Name, "actual": actual, "expected": string(acct.Auth),
		})))
	}
	if acct.Identity != "" && st.Email != "" && !strings.EqualFold(st.Email, acct.Identity) {
		return append(out, problem(scope, LevelFail, area, msg.New("auth.identity_mismatch", map[string]string{
			"account": acct.Name, "actual": st.Email, "expected": acct.Identity,
		})))
	}
	out = append(out, line(scope, LevelOK, area, msg.Text("doctor.account", map[string]string{
		"account": acct.Name, "method": methodName(acct.Agent, st.Method),
	})))
	if !st.Expires.IsZero() && st.Expires.Sub(r.d.Now) < expiringWithin {
		out = append(out, problem(scope, LevelWarn, area, msg.New("auth.expiring", map[string]string{
			"account": acct.Name, "date": st.Expires.Format(time.DateOnly),
		})))
	}
	if ws.Client != "" && st.Org != "" && !strings.EqualFold(st.Org, ws.Client) {
		out = append(out, line(scope, LevelInfo, area, msg.Text("doctor.org", map[string]string{"workspace": ws.Name, "org": st.Org})))
	}
	return out
}

// methodName says how an account is signed in, in the words of each agent.
func methodName(a profile.Agent, m profile.Auth) string {
	switch m {
	case profile.AuthAPIKey:
		return msg.Text("doctor.method.api_key", nil)
	case profile.AuthWIF:
		return msg.Text("doctor.method.wif", nil)
	}
	if a == profile.AgentCodex {
		return msg.Text("doctor.method.chatgpt", nil)
	}
	return msg.Text("doctor.method.claude", nil)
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
	path := filepath.Join(agent.AccountDir(r.d.Dirs, acct), "settings.json")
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
	path := filepath.Join(agent.AccountDir(r.d.Dirs, acct), "ide")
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
	path := filepath.Join(agent.AccountDir(r.d.Dirs, acct), "config.toml")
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
		"account": acct.Name, "method": methodName(acct.Agent, profile.AuthWIF),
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
