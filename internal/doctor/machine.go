package doctor

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/agent/claude"
	"github.com/hoangthaininh/squadrn-cli/internal/compat"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/shim"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// machine is the checks of the machine scope, in the order of the spec's sample: the
// profile, state, git, shims, agent versions, then what lies outside squadrn's folders.
func (r *runner) machine(p *probes) []Check {
	scope := msg.Text("doctor.scope.machine", nil)
	var out []Check
	add := func(c Check) { out = append(out, c) }
	if r.d.ProfileErr != nil {
		e := asMsg(r.d.ProfileErr)
		area := "profile"
		if e.Code == "config.invalid" {
			area = "config"
		}
		add(problem(scope, LevelFail, area, e))
	}
	if e := p.approval.value; e != nil && p.approval.err == nil {
		add(problem(scope, LevelWarn, "profile", e))
	}
	if _, err := state.LoadManifest(r.d.Dirs.State); err != nil {
		add(problem(scope, LevelFail, "state", asMsg(err)))
	} else if n, err := state.Pending(r.d.Dirs.State); err != nil {
		add(problem(scope, LevelFail, "state", asMsg(err)))
	} else if n > 0 {
		add(problem(scope, LevelWarn, "state", msg.New("state.pending", map[string]string{"count": strconv.Itoa(n)})))
	}
	switch {
	case p.git.err == nil:
		add(line(scope, LevelOK, "git", msg.Text("doctor.git.found", map[string]string{"version": p.git.value})))
	case timedOut(p.git.err):
		add(problem(scope, LevelWarn, "git", r.timeout("git --version")))
	default:
		add(problem(scope, LevelWarn, "git", missing("git", msg.Text("init.git_purpose", nil), msg.Text("url.git", nil))))
	}
	if r.d.HostErr != nil {
		add(problemWith(scope, LevelFail, "squadrn", msg.Text("doctor.host_failed", nil), asMsg(r.d.HostErr)))
	}
	if r.d.Machine == nil {
		return append(out, r.nameConflict(scope)...)
	}
	used := Agents(r.d.Machine)
	out = append(out, r.shims(scope, used)...)
	out = append(out, r.loginShell(scope)...)
	for _, a := range used {
		out = append(out, r.version(scope, a, p.installs[a])...)
	}
	if slices.Contains(used, profile.AgentClaude) {
		out = append(out, r.claudeMachine(scope, p.sandbox)...)
	}
	out = append(out, r.adoption(scope)...)
	out = append(out, r.credentialVars(scope, used)...)
	out = append(out, r.nameConflict(scope)...)
	out = append(out, r.core(scope)...)
	out = append(out, r.anchor(scope)...)
	out = append(out, r.unusedAccounts(scope)...)
	return append(out, r.completion(scope)...)
}

// completion is an info line when the user's shell does not load the Tab completion of sqd,
// with the command that adds it (ADR 0041). It is never a problem: sqd works without it.
func (r *runner) completion(scope string) []Check {
	if r.d.Completion == nil {
		return nil
	}
	file, on := r.d.Completion()
	if file == "" || on {
		return nil
	}
	return []Check{line(scope, LevelInfo, "completion", msg.Text("doctor.completion.off", map[string]string{"file": xdg.Abbreviate(file, r.d.Home)}))}
}

// loginShell warns when a login bash, as in tmux or over SSH, would not find the shims (ADR 0091). The
// shell doctor runs in can be right all the same.
func (r *runner) loginShell(scope string) []Check {
	if r.d.LoginShell == nil {
		return nil
	}
	file := r.d.LoginShell()
	if file == "" {
		return nil
	}
	return []Check{problem(scope, LevelWarn, "shim", msg.New("shim.login_shell", map[string]string{"file": xdg.Abbreviate(file, r.d.Home)}))}
}

// shims checks that claude and codex on PATH are the shims: one ok line for all, or a
// failure for each agent found elsewhere. Inside a session the shim started
// (SQUADRN_SHIM_DEPTH is set) the shim has taken its own folder off PATH (INV-8), so an agent
// found elsewhere says nothing about the user's shell: one info line says to check from a
// new shell instead (ADR 0055).
func (r *runner) shims(scope string, used []profile.Agent) []Check {
	dir := agent.ShimDir(r.d.Dirs)
	inSession := r.d.Getenv("SQUADRN_SHIM_DEPTH") != ""
	var ok, unchecked []string
	var out []Check
	for _, a := range used {
		path, found := lookPath(string(a), r.d.Getenv("PATH"))
		if found && samePath(filepath.Dir(path), dir) {
			ok = append(ok, string(a))
			continue
		}
		if inSession {
			unchecked = append(unchecked, string(a))
			continue
		}
		if !found {
			out = append(out, problem(scope, LevelFail, "shim", msg.New("shim.missing", map[string]string{
				"agent": string(a), "dir": xdg.Abbreviate(dir, r.d.Home),
			})))
			continue
		}
		out = append(out, problem(scope, LevelFail, "shim", msg.New("shim.not_first", map[string]string{
			"agent": string(a), "path": xdg.Abbreviate(path, r.d.Home), "dir": xdg.Abbreviate(dir, r.d.Home),
		})))
	}
	if len(out) == 0 && len(ok) > 0 {
		out = append(out, line(scope, LevelOK, "shim", msg.Text("doctor.shim.ok", map[string]string{
			"agents": joinAgents(ok), "count": strconv.Itoa(len(ok)), "dir": xdg.Abbreviate(dir, r.d.Home),
		})))
	}
	if len(unchecked) > 0 {
		out = append(out, line(scope, LevelInfo, "shim", msg.Text("doctor.shim.in_session", map[string]string{
			"agents": joinAgents(unchecked), "dir": xdg.Abbreviate(dir, r.d.Home),
		})))
	}
	return out
}

// joinAgents is one agent's name, or two joined with "and".
func joinAgents(names []string) string {
	if len(names) == 2 {
		return msg.Text("doctor.and", map[string]string{"first": names[0], "second": names[1]})
	}
	return names[0]
}

// version reports the agent's version against the range this release was tested with and
// the ceiling below which a newer one is accepted (ADR 0032).
func (r *runner) version(scope string, a profile.Agent, res *result[agent.Install]) []Check {
	c, _ := compat.For(string(a))
	area := string(a)
	switch {
	case errors.Is(res.err, agent.ErrNotInstalled):
		return []Check{problem(scope, LevelFail, area, missing(area, msg.Text("shim.purpose", nil), c.InstallURL))}
	case timedOut(res.err):
		return []Check{problem(scope, LevelWarn, area, r.timeout(area+" --version"))}
	}
	v := res.value.Version
	fit := c.Fit(v)
	if res.err != nil {
		fit = compat.FitUnreadable
	}
	text := msg.Text("doctor.version", map[string]string{"version": v, "min": c.MinVersion, "max": c.MaxVersion})
	switch fit {
	case compat.FitTested:
		return []Check{line(scope, LevelOK, area, text)}
	case compat.FitAccepted:
		return []Check{line(scope, LevelInfo, area, msg.Text("doctor.version_accepted", map[string]string{
			"version": v, "max": c.MaxVersion, "ceiling": c.Ceiling,
		}))}
	case compat.FitOlder:
		return []Check{problemWith(scope, LevelWarn, area, text, msg.New("agent.version_unsupported", map[string]string{
			"agent": area, "version": v, "min": c.MinVersion,
		}))}
	case compat.FitNewer:
		return []Check{problemWith(scope, LevelWarn, area, text, msg.New("agent.version_untested", map[string]string{
			"agent": area, "version": v, "min": c.MinVersion, "max": c.MaxVersion, "ceiling": c.Ceiling,
		}))}
	}
	return []Check{problem(scope, LevelWarn, area, msg.New("agent.version_unreadable", map[string]string{"agent": area}))}
}

// claudeMachine is what only Claude Code needs from the machine: the Linux sandbox, the
// shared Anthropic profile, and the user's own instructions kept out of every account.
func (r *runner) claudeMachine(scope, sandboxHelp string) []Check {
	var out []Check
	if r.d.GOOS == "linux" && r.d.Machine.Profile.UsesSandbox() {
		if programs, install := claude.MissingSandbox(func(name string) bool {
			_, ok := lookPath(name, r.d.Getenv("PATH"))
			return ok
		}); len(programs) > 0 {
			out = append(out, problem(scope, LevelFail, "sandbox", msg.New("dependency.sandbox_missing", map[string]string{
				"names": strings.Join(programs, " and "), "install": orDocs(install),
			})))
		} else if sandboxHelp != "" {
			out = append(out, problem(scope, LevelFail, "sandbox", msg.New("dependency.sandbox_blocked", map[string]string{"help": sandboxHelp})))
		}
		// claude doctor warns of it on Linux; it is a known limit, not something to fix.
		out = append(out, line(scope, LevelInfo, "sandbox", msg.Text("doctor.sandbox_glob", nil)))
	}
	if dir := r.anthropicDir(); activeProfile(dir) {
		out = append(out, problem(scope, LevelWarn, "anthropic", msg.New("auth.shared_profile", map[string]string{"dir": xdg.Abbreviate(dir, r.d.Home)})))
	}
	out = append(out, r.gatewaySignIn(scope)...)
	out = append(out, r.instructions(scope)...)
	return append(out, r.statusLines(scope)...)
}

// statusLines notes, in one line, the Claude accounts whose statusLine is the user's own rather than the
// one sync offers: its usage readings are then not recorded (ADR 0039). An account without
// statusLine is not synced yet, which its workspace reports.
func (r *runner) statusLines(scope string) []Check {
	var own []string
	for _, name := range sortedKeys(r.d.Machine.Profile.Accounts) {
		acct := r.d.Machine.Profile.Accounts[name]
		if acct.Agent != profile.AgentClaude {
			continue
		}
		if r.d.Machine.Homes().Adopts(acct) {
			if claude.HasStatusLine(r.d.Home) {
				own = append(own, name)
			}
			continue
		}
		settings, err := readAccountSettings(r.d.Machine.Homes().Dir(acct))
		if err != nil {
			continue
		}
		v, set := settings["statusLine"]
		if !set {
			continue
		}
		sl, _ := v.(map[string]any)
		command, _ := sl["command"].(string)
		if runsStatusline(command, r.d.Self) {
			continue
		}
		own = append(own, name)
	}
	if len(own) == 0 {
		return nil
	}
	return []Check{line(scope, LevelInfo, "usage", msg.Text("doctor.statusline.other", map[string]string{
		"accounts": joinNames(own), "count": strconv.Itoa(len(own)),
	}))}
}

// adoption checks the account that is the user's own ~/.claude (ADR 0079): that the profile still
// has it, that this shell does not send a claude started without the shim to another folder, and
// that a statusLine the user gave ~/.claude since the last sync shows.
func (r *runner) adoption(scope string) []Check {
	m := r.d.Machine
	if m.StaleAdoption != "" {
		return []Check{problem(scope, LevelWarn, "config", msg.New("account.adoption_stale", map[string]string{"name": m.StaleAdoption}))}
	}
	if m.Adopted == "" {
		return nil
	}
	var out []Check
	const dirVar = "CLAUDE_CONFIG_DIR"
	if v := r.d.Getenv(dirVar); v != "" {
		if _, ours := m.Homes().Named(profile.AgentClaude, v); !ours { // a session squadrn started sets it too
			out = append(out, problem(scope, LevelWarn, "env", msg.New("env.credential_override", map[string]string{"name": dirVar})))
		}
	}
	if layer, err := readSettings(m.Homes().Outside(m.Profile.Accounts[m.Adopted])); err == nil && layer["statusLine"] != nil && claude.HasStatusLine(r.d.Home) {
		out = append(out, line(scope, LevelInfo, "claude", msg.Text("doctor.statusline.adopted", map[string]string{"account": m.Adopted})))
	}
	return out
}

// joinNames joins names as "a", "a and b" or "a, b and c".
func joinNames(names []string) string {
	if len(names) == 1 {
		return names[0]
	}
	return msg.Text("doctor.and", map[string]string{"first": strings.Join(names[:len(names)-1], ", "), "second": names[len(names)-1]})
}

// runsStatusline reports whether a statusLine command is squadrn's statusline: this binary
// as sync writes it, or sqd or squadrn by name, as earlier docs told users to add it.
func runsStatusline(command, self string) bool {
	if !strings.HasSuffix(command, " statusline") {
		return false
	}
	bin := shellWord(command)
	return command == bin+" statusline" && (bin == "sqd" || bin == "squadrn") || sameFile(bin, self)
}

// anthropicDir is the shared Anthropic configuration folder a session outside squadrn uses.
func (r *runner) anthropicDir() string {
	if dir := r.d.Getenv("ANTHROPIC_CONFIG_DIR"); filepath.IsAbs(dir) {
		return dir
	}
	base := r.d.Getenv("XDG_CONFIG_HOME")
	if !filepath.IsAbs(base) {
		base = filepath.Join(r.d.Home, ".config")
	}
	return filepath.Join(base, "anthropic")
}

// activeProfile reports whether dir has an active profile: the one active_config names, or
// default when there is no active_config. Only names are read, never a profile's content.
func activeProfile(dir string) bool {
	name := "default"
	if b, err := os.ReadFile(filepath.Join(dir, "active_config")); err == nil { //nolint:gosec // a profile name
		name = strings.TrimSpace(string(b))
	}
	if name == "" || strings.ContainsAny(name, `/\`) {
		return false
	}
	_, err := os.Stat(filepath.Join(dir, "configs", name+".json")) //nolint:gosec // name holds no separator, checked above
	return err == nil
}

// instructions warns when ~/.claude/CLAUDE.md or ~/.claude/rules exists and an account's
// claudeMdExcludes lacks it, since Claude Code may load it as an ancestor's file.
func (r *runner) instructions(scope string) []Check {
	targets := []struct{ path, entry string }{
		{filepath.Join(r.d.Home, ".claude", "CLAUDE.md"), filepath.Join(r.d.Home, ".claude", "CLAUDE.md")},
		{filepath.Join(r.d.Home, ".claude", "rules"), filepath.Join(r.d.Home, ".claude", "rules") + "/**"},
	}
	var out []Check
	for _, t := range targets {
		if _, err := os.Stat(t.path); err != nil {
			continue
		}
		for _, name := range sortedKeys(r.d.Machine.Profile.Accounts) {
			acct := r.d.Machine.Profile.Accounts[name]
			if acct.Agent != profile.AgentClaude || acct.OwnSetup || r.d.Machine.Homes().Adopts(acct) {
				continue
			}
			settings, err := readAccountSettings(r.d.Machine.Homes().Dir(acct))
			if err != nil {
				continue // a missing account is reported in its workspace
			}
			list, _ := settings["claudeMdExcludes"].([]any)
			if !slices.Contains(list, any(t.entry)) {
				out = append(out, problem(scope, LevelWarn, "claude", msg.New("instructions.not_excluded", map[string]string{
					"path": xdg.Abbreviate(t.path, r.d.Home), "account": name,
				})))
			}
		}
	}
	return out
}

// credentialVars warns about each variable of this shell that chooses where an agent signs
// in and that the shim unsets for every account of that agent: a session started without
// the shim, from an IDE for example, would sign in with it.
func (r *runner) credentialVars(scope string, used []profile.Agent) []Check {
	m := r.d.Machine
	var out []Check
	for _, ad := range m.Adapters() {
		if !slices.Contains(used, profile.Agent(ad.Name())) {
			continue
		}
		var names []string
		first := true
		for _, name := range sortedKeys(m.Profile.Accounts) {
			acct := m.Profile.Accounts[name]
			if string(acct.Agent) != ad.Name() {
				continue
			}
			var unset []string
			for _, v := range ad.Env(acct, profile.Workspace{}) {
				if v.Value == nil && v.Name != "CLAUDE_CONFIG_DIR" && v.Name != "ANTHROPIC_CONFIG_DIR" { // see adoption
					unset = append(unset, v.Name)
				}
			}
			if first {
				names, first = unset, false
				continue
			}
			names = slices.DeleteFunc(names, func(n string) bool { return !slices.Contains(unset, n) })
		}
		for _, name := range names {
			if r.d.Getenv(name) != "" {
				out = append(out, problem(scope, LevelWarn, "env", msg.New("env.credential_override", map[string]string{"name": name})))
			}
		}
	}
	return out
}

// nameConflict warns when sqd on PATH is another program than squadrn.
func (r *runner) nameConflict(scope string) []Check {
	path, ok := lookPath("sqd", r.d.Getenv("PATH"))
	if !ok || sameFile(path, r.d.Self) {
		return nil
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil && filepath.Base(resolved) == "squadrn" {
		return nil // another copy of squadrn, such as a second install
	}
	return []Check{problem(scope, LevelWarn, "sqd", msg.New("install.name_conflict", map[string]string{"path": xdg.Abbreviate(path, r.d.Home)}))}
}

// core checks the squadrn the hooks of this version's core plugin run, then that the folder
// holds what this binary would unpack. The shim unpacks a missing folder, so that is a
// warning; hooks that run another program fail every hook, so that is a failure.
func (r *runner) core(scope string) []Check {
	coreMissing := []Check{problem(scope, LevelWarn, "plugin", msg.New("state.core_missing", map[string]string{"version": r.d.Version}))}
	if _, err := os.Lstat(agent.CoreDir(r.d.Dirs, r.d.Version)); err != nil {
		return []Check{problemWith(scope, LevelWarn, "plugin", msg.Text("doctor.core.not_unpacked", map[string]string{"version": r.d.Version}),
			msg.New("state.core_missing", map[string]string{"version": r.d.Version}))}
	}
	bins, err := hookBinaries(r.hooksFile())
	if err != nil {
		return coreMissing
	}
	for _, bin := range bins {
		if bin == "" || !sameFile(bin, r.d.Self) {
			return []Check{problem(scope, LevelFail, "plugin", msg.New("hook.binary_invalid", map[string]string{"path": xdg.Abbreviate(bin, r.d.Home)}))}
		}
	}
	files, err := shim.PluginFiles(r.d.Machine.Host.Binary)
	if err != nil || !shim.CoreHolds(r.d.Dirs, r.d.Version, files) {
		return coreMissing
	}
	return nil
}

// anchor warns when <data>/dirs.json does not record this home and these folders: a session
// started with another $HOME would then not find the profile (ADR 0043).
func (r *runner) anchor(scope string) []Check {
	path := filepath.Join(r.d.Dirs.Data, xdg.AnchorFile)
	if a, ok := xdg.ReadAnchor(path); ok && a == xdg.AnchorFor(r.d.Home, r.d.Dirs) {
		return nil
	}
	return []Check{problem(scope, LevelWarn, "state", msg.New("state.anchor_stale", map[string]string{"path": xdg.Abbreviate(path, r.d.Home)}))}
}

// hooksFile is the hooks.json of this version's core plugin.
func (r *runner) hooksFile() string {
	return filepath.Join(agent.CoreDir(r.d.Dirs, r.d.Version), "squadrn-core", "hooks", "hooks.json")
}

// missing is dependency.missing for a program doctor looked for.
func missing(name, purpose, url string) *msg.Error {
	return msg.New("dependency.missing", map[string]string{"name": name, "purpose": purpose, "install_url": url})
}

// unusedAccounts is an info line naming the account folders the profile no longer has, as
// after an account is removed from squadrn.toml: they keep a sign-in and history, and
// self uninstall stops their background sessions too. account purge deletes them.
func (r *runner) unusedAccounts(scope string) []Check {
	var names []string
	for _, ag := range profile.Agents() {
		root := filepath.Join(r.d.Machine.Homes().Root(), string(ag))
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, e := range entries {
			acct, ok := r.d.Machine.Profile.Accounts[e.Name()]
			if e.IsDir() && (!ok || acct.Agent != ag) && !slices.Contains(names, e.Name()) {
				names = append(names, e.Name())
			}
		}
	}
	if len(names) == 0 {
		return nil
	}
	slices.Sort(names)
	return []Check{line(scope, LevelInfo, "account", msg.Text("doctor.unused_accounts", map[string]string{"names": strings.Join(names, ", ")}))}
}

// orDocs is install, or, with no package manager found, the command that opens the
// sandbox's prerequisites in a browser.
func orDocs(install string) string {
	if install != "" {
		return install
	}
	return "xdg-open " + msg.Text("doctor.url.sandbox", nil)
}
