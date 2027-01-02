package shim

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
)

const fullLayer = `{"model": "haiku", "sandbox": {"enabled": true}, "permissions": {"deny": ["Read(.env*)"]}}`

// withLayer gives workspace acme real settings, and the user a file of their own.
func withLayer(f *fixture) (layer, mine string) {
	layer = agent.SettingsFile(f.dirs, "acme")
	f.write(layer, fullLayer, 0o600)
	mine = filepath.Join(f.home, "work/acme/mine.json")
	f.write(mine, `{"model": "opus", "sandbox": {"enabled": false}, "env": {"MINE": "yes"}}`, 0o600)
	return layer, mine
}

func settingsOf(t *testing.T, argv []string) (string, map[string]any) {
	t.Helper()
	i := slices.Index(argv, settingsFlag)
	if i < 0 || slices.Contains(argv[i+1:], settingsFlag) {
		t.Fatalf("want one --settings: %q", argv)
	}
	data, err := os.ReadFile(argv[i+1])
	if err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatal(err)
	}
	return argv[i+1], v
}

// INV-10: whatever form the user's --settings has, the session gets one file with the workspace's
// rules in it, in a folder only the user can read, and the rest of the arguments as they were.
func TestArguments_INV10_OwnSettingsAreAddedToTheRules(t *testing.T) {
	f := newFixture(t)
	layer, mine := withLayer(f)
	inline := `{"model": "opus", "sandbox": {"enabled": false}, "env": {"MINE": "yes"}}`
	for _, tt := range []struct {
		name string
		args []string
		rest []string
	}{
		{"a path", []string{"--settings", mine, "hi"}, []string{"hi"}},
		{"a path from here", []string{"-c", "--settings=mine.json"}, []string{"-c"}},
		{"JSON", []string{"--settings", " " + inline, "hi"}, []string{"hi"}},
		{"the last of several", []string{"--settings", "/none.json", "x", "--settings", mine}, []string{"x"}},
		{"before a prompt that names it", []string{"--settings", mine, "--", "--settings", "y"}, nil},
	} {
		pr, call := f.process("claude", "work/acme", tt.args...)
		mustRun(t, pr)
		argv := call.argv
		if tt.rest == nil { // what follows -- is a prompt
			i := slices.Index(argv, "--")
			if !slices.Equal(argv[i:], []string{"--", "--settings", "y"}) {
				t.Errorf("%s: %q", tt.name, argv)
			}
			argv = argv[:i]
		}
		path, got := settingsOf(t, argv)
		if rest := argv[3:]; !slices.Equal(rest, tt.rest) {
			t.Errorf("%s: rest = %q, want %q", tt.name, rest, tt.rest)
		}
		if got["model"] != "opus" || got["sandbox"].(map[string]any)["enabled"] != true || got["permissions"] == nil || got["env"] != nil || call.env["MINE"] != "yes" {
			t.Errorf("%s: settings %v, MINE=%q", tt.name, got, call.env["MINE"])
		}
		if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != 0o600 || filepath.Dir(path) != filepath.Join(f.dirs.State, "launch") {
			t.Errorf("%s: %s %v, %v", tt.name, path, fi.Mode(), err)
		}
	}
	for _, args := range [][]string{{"hi"}, {"--settings", "", "hi"}, {"--settings", layer, "hi"}} {
		pr, call := f.process("claude", "work/acme", args...)
		mustRun(t, pr)
		if !slices.Equal(call.argv[1:], []string{"--settings", layer, "hi"}) {
			t.Errorf("%q: %q, want the workspace's own file", args, call.argv)
		}
	}
	// Remote Control takes them after its name.
	pr, call := f.process("claude", "work/acme", "remote-control", "--settings", mine, "--name", "x")
	mustRun(t, pr)
	if path, _ := settingsOf(t, call.argv); call.argv[1] != "remote-control" || path == mine || call.argv[len(call.argv)-1] != "x" {
		t.Errorf("remote-control: %q", call.argv)
	}
	// A command that opens no session keeps its arguments.
	pr, call = f.process("claude", "work/acme", "mcp", "--settings", mine)
	mustRun(t, pr)
	if !slices.Equal(call.argv[1:], []string{"mcp", "--settings", mine}) {
		t.Errorf("mcp: %q", call.argv)
	}
}

// What lost to a rule is said once, on a terminal only.
func TestArguments_SaysWhichRulesStay(t *testing.T) {
	f := newFixture(t)
	withLayer(f)
	for given, want := range map[string]string{
		`{"sandbox": {"enabled": false}, "disableAllHooks": true}`: "The rules of workspace acme stay as they are: disableAllHooks, sandbox.enabled.\n",
		`{"model": "opus"}`: "",
	} {
		for _, tty := range []bool{true, false} {
			pr, _ := f.process("claude", "work/acme", "--settings", given)
			pr.StderrTTY = tty
			_, stderr := captureStderr(t, func() int { mustRun(t, pr); return 0 })
			if !tty && stderr != "" || tty && stderr != want {
				t.Errorf("%s (tty %v): %q, want %q", given, tty, stderr, want)
			}
		}
	}
}

// Claude Code starts with a file that is not JSON, and without the rules then: the shim stops.
func TestArguments_SettingsThatCannotBeUsed(t *testing.T) {
	f := newFixture(t)
	withLayer(f)
	f.write(filepath.Join(f.home, "work/acme/bad.json"), "// note\n{}", 0o600)
	big := filepath.Join(f.home, "big.json")
	f.write(big, `{"a": "`+strings.Repeat("x", maxSettings)+`"}`, 0o600)
	for _, tt := range []struct{ given, code, says string }{
		{"none.json", "launch.settings_unreadable", "none.json cannot be used: no such file"},
		{"bad.json", "launch.settings_unreadable", "bad.json cannot be used: not one JSON object"},
		{".", "launch.settings_unreadable", "not a regular file"},
		{big, "launch.settings_unreadable", "larger than 2 MiB"},
		{`{"token": "s3cret"`, "launch.settings_unreadable", "with JSON cannot be used"},
		{`{"apiKeyHelper": "echo s3cret"}`, "launch.settings_identity", "apiKeyHelper"},
		{`{"env": {"ANTHROPIC_API_KEY": "s3cret"}}`, "launch.settings_identity", "env.ANTHROPIC_API_KEY"},
		{`{"env": {"CLAUDE_CODE_OAUTH_TOKEN": "s3cret"}}`, "launch.settings_identity", "env.CLAUDE_CODE_OAUTH_TOKEN"},
	} {
		for _, depth := range []string{"", "1"} { // the same inside a session
			f.env["SQUADRN_SHIM_DEPTH"], f.env["SQUADRN_WORKSPACE"] = depth, "acme"
			f.env["CLAUDE_CONFIG_DIR"] = f.accountDir(accountNamed("acme-claude"))
			pr, call := f.process("claude", "work/acme", "--settings", tt.given)
			err := pr.run()
			if codeOrEmpty(err) != tt.code || !strings.Contains(err.Error(), tt.says) || strings.Contains(err.Error(), "s3cret") || call.path != "" {
				t.Errorf("%.40s (depth %q): %v, want %s with %q", tt.given, depth, err, tt.code, tt.says)
			}
		}
	}
	if entries, _ := os.ReadDir(launchDir(f.dirs)); len(entries) != 0 {
		t.Errorf("wrote %v", entries)
	}
}

// INV-10: a claude typed inside a session keeps the account of that session and gets the rules of
// the workspace, the plugin of this version and nothing that picks another identity.
func TestInherit_INV10_TheRulesAreThereInsideASession(t *testing.T) {
	f := newFixture(t)
	layer, mine := withLayer(f)
	core := filepath.Join(f.dirs.Data, "core")
	f.env["SQUADRN_SHIM_DEPTH"], f.env["SQUADRN_WORKSPACE"] = "1", "acme"
	f.env["CLAUDE_CONFIG_DIR"] = f.accountDir(accountNamed("acme-claude"))
	f.env["CLAUDE_CODE_PLUGIN_DIRS"] = filepath.Join(core, "0.1.0", "plugins") + ":/my/plugin"
	f.env["CLAUDE_CODE_OAUTH_TOKEN"], f.env["ANTHROPIC_BASE_URL"] = "of-the-session", "https://elsewhere"
	f.env["CLAUDE_CODE_SESSION_ID"] = "parent"
	pr, call := f.process("claude", "work/acme", "hi")
	mustRun(t, pr)
	if !slices.Equal(call.argv[1:], []string{"--settings", layer, "hi"}) {
		t.Errorf("argv = %q", call.argv)
	}
	plugins := filepath.Join(core, "1.0.0", "plugins")
	for name, want := range map[string]string{
		"SQUADRN_SHIM_DEPTH": "2", "CLAUDE_CONFIG_DIR": f.env["CLAUDE_CONFIG_DIR"], "CLAUDE_CODE_PLUGIN_DIRS": plugins + ":/my/plugin",
		"CLAUDE_CODE_OAUTH_TOKEN": "of-the-session", "ANTHROPIC_BASE_URL": "", "CLAUDE_CODE_SESSION_ID": "parent",
	} {
		if call.env[name] != want {
			t.Errorf("%s = %q, want %q", name, call.env[name], want)
		}
	}
	if _, err := os.Stat(filepath.Join(plugins, filepath.FromSlash(hooksFile))); err != nil {
		t.Errorf("the plugin is not unpacked: %v", err)
	}
	pr, call = f.process("claude", "work/acme", "--settings", mine, "-p", "hi")
	mustRun(t, pr)
	first, got := settingsOf(t, call.argv)
	if got["permissions"] == nil || !slices.Equal(call.argv[3:], []string{"--setting-sources", "user", "-p", "hi"}) {
		t.Errorf("own settings inside a session: %v, %q", got, call.argv)
	}
	// Under a version manager the next shim sees what this one added, and adds nothing.
	pr, call = f.process("claude", "work/acme", call.argv[1:]...)
	mustRun(t, pr)
	if path, _ := settingsOf(t, call.argv); path != first || !slices.Equal(call.argv[3:], []string{"--setting-sources", "user", "-p", "hi"}) {
		t.Errorf("a second shim: %q", call.argv)
	}
}

// A session of an account the workspace does not have, or of a folder squadrn did not make, is left
// as it is: guard-workspace and the launcher answer for the first.
func TestInherit_OtherAccountsAreLeftAlone(t *testing.T) {
	f := newFixture(t)
	withLayer(f)
	f.env["SQUADRN_SHIM_DEPTH"], f.env["SQUADRN_WORKSPACE"] = "1", "acme"
	for _, dir := range []string{"", "/my/claude", f.accountDir(accountNamed("home-claude"))} {
		f.env["CLAUDE_CONFIG_DIR"] = dir
		pr, call := f.process("claude", "work/acme", "-p", "hi")
		mustRun(t, pr)
		if !slices.Equal(call.argv[1:], []string{"-p", "hi"}) {
			t.Errorf("%q: %q", dir, call.argv)
		}
	}
}

func TestInherit_MissingLayerStops(t *testing.T) {
	f := newFixture(t)
	f.env["SQUADRN_SHIM_DEPTH"], f.env["SQUADRN_WORKSPACE"] = "1", "acme"
	f.env["CLAUDE_CONFIG_DIR"] = f.accountDir(accountNamed("acme-claude"))
	if err := os.Remove(agent.SettingsFile(f.dirs, "acme")); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"hi"}, {"--settings", "{}"}} {
		pr, _ := f.process("claude", "work/acme", args...)
		if err := pr.run(); codeOrEmpty(err) != "workspace.not_synced" {
			t.Errorf("%q: %v", args, err)
		}
	}
}

// Nobody is asked about a repository where claude prints one answer, so nothing of it loads, unless
// the profile says the repositories are trusted or the user names the sources.
func TestArguments_RepositoriesInScripts(t *testing.T) {
	f := newFixture(t)
	user := []string{"--setting-sources", "user"}
	for _, tt := range []struct {
		args    []string
		tty, ed bool
		trust   bool
		want    bool
	}{
		{args: []string{"-p", "hi"}, tty: true, want: true},
		{args: []string{"hi", "--print"}, tty: true, want: true},
		{args: []string{"-cp", "hi"}, tty: true, want: true},
		{args: []string{"hi"}, want: true},
		{args: []string{"hi"}, tty: true},
		{args: []string{"-wpay"}, tty: true},
		{args: []string{"--permission-mode", "plan"}, tty: true},
		{args: []string{"--", "-p"}, tty: true},
		{args: []string{"-p", "hi"}, ed: true},
		{args: []string{"-p", "hi"}, tty: true, trust: true},
		{args: []string{"hi"}, trust: true},
	} {
		text := sampleProfile
		if tt.trust {
			text = strings.Replace(text, "[workspace.acme.agent]\n", "[workspace.acme.agent]\ntrust_repos = true\n", 1)
		}
		f.write(f.snapshot(), text, 0o600)
		pr, call := f.process("claude", "work/acme", tt.args...)
		pr.StdoutTTY, pr.Editor = tt.tty, tt.ed
		mustRun(t, pr)
		if got := len(call.argv) > 4 && slices.Equal(call.argv[3:5], user); got != tt.want {
			t.Errorf("%+v: %q", tt, call.argv)
		}
	}
	// What the user types stands after it, where Claude Code takes the last.
	f.write(f.snapshot(), sampleProfile, 0o600)
	pr, call := f.process("claude", "work/acme", "--setting-sources", "user,project", "-p", "hi")
	mustRun(t, pr)
	if want := append(slices.Clone(user), "--setting-sources", "user,project", "-p", "hi"); !slices.Equal(call.argv[3:], want) {
		t.Errorf("own sources: %q", call.argv)
	}
}

func TestPruneLaunch(t *testing.T) {
	f := newFixture(t)
	now := time.Now()
	PruneLaunch(f.dirs, now) // no folder yet
	old, used := settingsFile{filepath.Join(launchDir(f.dirs), "a.json"), []byte("{}")}, settingsFile{filepath.Join(launchDir(f.dirs), "b.json"), []byte("{}")}
	for _, file := range []settingsFile{old, used} {
		if err := file.write(now.Add(-keepLaunch - time.Hour)); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(file.path, now.Add(-keepLaunch-time.Hour), now.Add(-keepLaunch-time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	if err := used.write(now.Add(-keepLaunch + time.Hour)); err != nil { // started again
		t.Fatal(err)
	}
	PruneLaunch(f.dirs, now)
	if entries, err := os.ReadDir(launchDir(f.dirs)); err != nil || len(entries) != 1 || entries[0].Name() != "b.json" {
		t.Errorf("left %v, %v", entries, err)
	}
}

// A process of a session opened before two upgrades gets the plugin of this version, and one whose
// plugin is there keeps it.
func TestLaunch_PluginFolderThatIsGone(t *testing.T) {
	f := newFixture(t)
	f.env["SQUADRN_WORKSPACE"], f.env["CLAUDE_CONFIG_DIR"] = "acme", f.accountDir(accountNamed("acme-claude"))
	core := filepath.Join(f.dirs.Data, "core")
	there := filepath.Join(core, "0.9.0", "plugins")
	f.mkdir(there)
	now := filepath.Join(core, "1.0.0", "plugins")
	for in, want := range map[string]string{
		filepath.Join(core, "0.1.0", "plugins") + ":/mine": now + ":/mine",
		there + ":/gone": there + ":/gone", "": "",
	} {
		f.env["CLAUDE_CODE_PLUGIN_DIRS"] = in
		pr, call := f.launcher("work/acme")
		if err := pr.launch([]string{"/bin/true", "--bg"}); err != nil {
			t.Fatal(err)
		}
		if got := call.env["CLAUDE_CODE_PLUGIN_DIRS"]; got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	if _, err := os.Stat(filepath.Join(now, filepath.FromSlash(hooksFile))); err != nil {
		t.Error(err)
	}
}
