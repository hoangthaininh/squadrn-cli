package shim

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

func TestUnpack_ConcurrentShimsLeaveOneWholeCopy(t *testing.T) {
	dirs := xdg.Dirs{Data: t.TempDir()}
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for range 8 {
		wg.Go(func() { errs <- Unpack(dirs, "2.0.0", "/opt/sq/squadrn") })
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("Unpack() = %v", err)
		}
	}
	core := filepath.Join(dirs.Data, "core")
	entries, err := os.ReadDir(core)
	if err != nil || len(entries) != 1 || entries[0].Name() != "2.0.0" {
		t.Fatalf("core holds %v (%v), want only 2.0.0 and no temporary folder", entries, err)
	}
	manifest := filepath.Join(agent.CoreDir(dirs, "2.0.0"), "squadrn-core", ".claude-plugin", "plugin.json")
	if b, err := os.ReadFile(manifest); err != nil || len(b) == 0 {
		t.Fatalf("plugin.json = %q, %v", b, err)
	}
	if err := Unpack(dirs, "2.0.0", "/opt/sq/squadrn"); err != nil {
		t.Fatalf("Unpack() of a present version = %v", err)
	}
}

func TestUnpack_FailureIsCoreMissing(t *testing.T) {
	data := t.TempDir()
	if err := os.WriteFile(filepath.Join(data, "core"), nil, 0o600); err != nil { // a file blocks the folder
		t.Fatal(err)
	}
	err := Unpack(xdg.Dirs{Data: data}, "2.0.0", "/opt/sq/squadrn")
	var e *msg.Error
	if !errors.As(err, &e) || e.Code != "state.core_missing" || e.Args["version"] != "2.0.0" {
		t.Fatalf("Unpack() = %v", err)
	}
}

func TestUnpack_BadSourceLeavesNoTemporaryFolder(t *testing.T) {
	dirs := xdg.Dirs{Data: t.TempDir()}
	bad := fstest.MapFS{"squadrn-core/a": &fstest.MapFile{Data: []byte("x")}, "squadrn-core/b": &fstest.MapFile{Mode: fs.ModeSymlink}}
	if err := unpack(dirs, "3.0.0", "/opt/sq/squadrn", errFS{bad}); err == nil {
		t.Fatal("unpack() of a failing source succeeded")
	}
	entries, _ := os.ReadDir(filepath.Join(dirs.Data, "core"))
	if len(entries) != 0 {
		t.Fatalf("core holds %v after a failure", entries)
	}
}

// errFS fails to read one file, as a broken embed never would, to reach the error path.
type errFS struct{ fstest.MapFS }

func (e errFS) Open(name string) (fs.File, error) {
	if name == "squadrn-core/b" {
		return nil, fs.ErrPermission
	}
	return e.MapFS.Open(name)
}

func TestUnpack_RendersHooksWithTheQuotedBinary(t *testing.T) {
	dirs := xdg.Dirs{Data: t.TempDir()}
	binary := filepath.Join(t.TempDir(), "O'Neil", "my apps", "squadrn")
	if err := os.MkdirAll(filepath.Dir(binary), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(binary, []byte("#!/bin/sh\necho \"ran $*\"\n"), 0o700); err != nil { //nolint:gosec // a test binary
		t.Fatal(err)
	}
	if err := Unpack(dirs, "2.0.0", binary); err != nil {
		t.Fatal(err)
	}
	hooksDir := filepath.Join(agent.CoreDir(dirs, "2.0.0"), "squadrn-core", "hooks")
	if _, err := os.Stat(filepath.Join(hooksDir, "hooks.json.tmpl")); err == nil {
		t.Error("the template was written next to hooks.json")
	}
	data, err := os.ReadFile(filepath.Join(hooksDir, "hooks.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Hooks map[string][]struct {
			Matcher string
			Hooks   []struct {
				Type, Command string
				Timeout       int
				Async         bool
			}
		}
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("hooks.json is not JSON: %v\n%s", err, data)
	}
	type want struct {
		hook, matcher string
		timeout       int
		async         bool
		missingCode   int // the exit code once the binary is gone
	}
	track := want{"track-session", "", 10, true, 0}
	events := map[string][]want{
		"PreToolUse":       {{"guard-bash", "Bash", 0, false, 2}},
		"PostToolUse":      {track},
		"Notification":     {{"track-session", "permission_prompt|idle_prompt|elicitation_dialog|elicitation_url_dialog", 10, true, 0}},
		"SessionStart":     {track},
		"SessionEnd":       {{"track-session", "", 5, false, 0}}, // not in the background: the session is ending
		"Stop":             {{"gate-typecheck", "", 180, false, 0}, track},
		"Interrupt":        {track}, // Claude Code 2.1.335 or later; older ones pass over it
		"StopFailure":      {{"notify-limit", "rate_limit|oauth_org_not_allowed|account_on_hold|billing_error|authentication_failed", 10, false, 0}, track},
		"UserPromptSubmit": {{"guard-workspace", "", 0, false, 2}, track},
	}
	if len(doc.Hooks) != len(events) {
		t.Fatalf("events = %v", doc.Hooks)
	}
	run := func(command string) (string, string, int) {
		var stdout, stderr strings.Builder
		cmd := exec.Command("/bin/sh", "-c", command)
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := cmd.Run()
		code := 0
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			code = ee.ExitCode()
		} else if err != nil {
			t.Fatal(err)
		}
		return stdout.String(), stderr.String(), code
	}
	for event, wants := range events {
		groups := doc.Hooks[event]
		if len(groups) != len(wants) {
			t.Fatalf("%s = %+v", event, groups)
		}
		for i, w := range wants {
			if len(groups[i].Hooks) != 1 || groups[i].Matcher != w.matcher {
				t.Fatalf("%s[%d] = %+v", event, i, groups[i])
			}
			hook := groups[i].Hooks[0]
			if hook.Type != "command" || hook.Timeout != w.timeout || hook.Async != w.async {
				t.Fatalf("%s[%d] hook = %+v", event, i, hook)
			}
			if out, _, code := run(hook.Command); code != 0 || out != "ran internal hook "+w.hook+"\n" {
				t.Fatalf("%s[%d]: the shell runs %q (exit %d)", event, i, out, code)
			}
		}
	}
	// A binary gone after unpacking blocks with squadrn's reason, not the shell's: Claude Code
	// lets the prompt through on exit 2 with "No such file" from the shell. Stop exits 0
	// with the same reason: exit 2 there would keep Claude working forever. StopFailure
	// exits 0 too: Claude Code ignores its exit code. track-session exits 0 in silence: it
	// runs on every event, and the other hooks already say what is wrong.
	if err := os.Remove(binary); err != nil {
		t.Fatal(err)
	}
	for event, wants := range events {
		for i, w := range wants {
			_, stderr, code := run(doc.Hooks[event][i].Hooks[0].Command)
			if code != w.missingCode || strings.Contains(stderr, "No such file") {
				t.Fatalf("%s[%d], missing binary: exit %d, stderr %q", event, i, code, stderr)
			}
			if said := strings.Contains(stderr, "squadrn hook cannot run, "+binary+" is missing"); said == (w.hook == "track-session") {
				t.Fatalf("%s[%d], missing binary: stderr %q", event, i, stderr)
			}
		}
	}
}

func TestUnpack_RefusesARelativeBinary(t *testing.T) {
	dirs := xdg.Dirs{Data: t.TempDir()}
	for _, binary := range []string{"", "squadrn"} {
		if err := Unpack(dirs, "2.0.0", binary); err == nil {
			t.Errorf("Unpack with binary %q succeeded", binary)
		}
	}
	if _, err := os.Stat(filepath.Join(dirs.Data, "core", "2.0.0")); err == nil {
		t.Error("a refused unpack left the version folder")
	}
}

func TestUnpack_BrokenTemplateFails(t *testing.T) {
	dirs := xdg.Dirs{Data: t.TempDir()}
	for name, body := range map[string]string{"parse": "{{.Binary", "field": "{{.Nope}}"} {
		src := fstest.MapFS{"squadrn-core/hooks/hooks.json.tmpl": &fstest.MapFile{Data: []byte(body)}}
		if err := unpack(dirs, "4.0.0-"+name, "/x", src); err == nil {
			t.Errorf("%s: unpack() of a broken template succeeded", name)
		}
	}
}

func TestHookBinary(t *testing.T) {
	dir := t.TempDir()
	cellar := filepath.Join(dir, "Cellar", "squadrn", "1.0.0", "bin", "squadrn")
	writeExec(t, cellar)
	bin := filepath.Join(dir, "bin")
	shims := filepath.Join(dir, "shims")
	for _, d := range []string{bin, shims} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	stable := filepath.Join(bin, "squadrn")
	if err := os.Symlink(cellar, stable); err != nil {
		t.Fatal(err)
	}
	shim := filepath.Join(shims, "claude")
	if err := os.Symlink(stable, shim); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(dir, "other")
	writeExec(t, filepath.Join(other, "squadrn"))
	realResolved, _ := filepath.EvalSymlinks(cellar)
	tests := []struct{ name, self, path, want string }{
		{"stable path on PATH", cellar, "relative:" + other + ":" + bin, stable},
		{"shim link, squadrn on PATH", shim, shims + ":" + bin, stable},
		{"not on PATH", shim, shims, realResolved},
		{"missing binary", filepath.Join(dir, "gone"), bin, filepath.Join(dir, "gone")},
	}
	for _, tt := range tests {
		if got := HookBinary(tt.self, tt.path); got != tt.want {
			t.Errorf("%s: HookBinary = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func writeExec(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o700); err != nil { //nolint:gosec // a test binary
		t.Fatal(err)
	}
}

// A core folder of the running version whose hooks.json is not the one this binary renders,
// because the binary moved or the file was damaged, is replaced rather than kept forever.
func TestUnpack_RepairsHooksOfThePresentVersion(t *testing.T) {
	dirs := xdg.Dirs{Data: t.TempDir()}
	hooks := filepath.Join(agent.CoreDir(dirs, "5.0.0"), filepath.FromSlash(hooksFile))
	if err := Unpack(dirs, "5.0.0", "/old/squadrn"); err != nil {
		t.Fatal(err)
	}
	if err := Unpack(dirs, "5.0.0", "/new/squadrn"); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(hooks); err != nil || !strings.Contains(string(b), "/new/squadrn") || strings.Contains(string(b), "/old/squadrn") {
		t.Fatalf("hooks.json after a move = %q, %v", b, err)
	}
	if err := os.WriteFile(hooks, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Unpack(dirs, "5.0.0", "/new/squadrn"); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(hooks); err != nil || !json.Valid(b) {
		t.Fatalf("damaged hooks.json was not repaired: %q, %v", b, err)
	}
	entries, err := os.ReadDir(filepath.Join(dirs.Data, "core"))
	if err != nil || len(entries) != 1 {
		t.Fatalf("core holds %v (%v), want only 5.0.0", entries, err)
	}
}

// Repairing a present version swaps the folders in one step where the file system can, so
// a session that loads the plugin meanwhile always finds its hooks.
func TestUnpack_RepairNeverLeavesTheFolderMissing(t *testing.T) {
	probe := t.TempDir()
	a, b := filepath.Join(probe, "a"), filepath.Join(probe, "b")
	for _, d := range []string{a, b} {
		if err := os.Mkdir(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := exchange(a, b); err != nil {
		t.Skipf("this file system cannot swap folders: %v", err)
	}
	dirs := xdg.Dirs{Data: t.TempDir()}
	hooks := filepath.Join(agent.CoreDir(dirs, "6.0.0"), filepath.FromSlash(hooksFile))
	if err := Unpack(dirs, "6.0.0", "/bin/squadrn-0"); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	missing := make(chan error, 1)
	go func() {
		defer close(missing)
		for {
			select {
			case <-done:
				return
			default:
			}
			if _, err := os.Stat(hooks); err != nil {
				missing <- err
				return
			}
		}
	}()
	for i := 1; i <= 10; i++ {
		if err := Unpack(dirs, "6.0.0", "/bin/squadrn-"+strings.Repeat("x", i)); err != nil {
			t.Fatal(err)
		}
	}
	close(done)
	if err := <-missing; err != nil {
		t.Fatalf("hooks.json went missing during a repair: %v", err)
	}
	entries, err := os.ReadDir(filepath.Join(dirs.Data, "core"))
	if err != nil || len(entries) != 1 {
		t.Fatalf("core holds %v (%v), want only 6.0.0", entries, err)
	}
}
