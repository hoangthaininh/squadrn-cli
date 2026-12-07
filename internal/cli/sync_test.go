package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/agent/agenttest"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/shim"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
	"github.com/hoangthaininh/squadrn-cli/internal/workspace"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

func TestParseCommands_TakesNamesAtTheCommandColumn(t *testing.T) {
	help := "Usage: claude [options] [command] [prompt]\n\nOptions:\n  -h, --help   Show help\n\n" +
		"Commands:\n" +
		"  agents [options]        List configured agents\n" +
		"  plugin|plugins          Manage plugins; this description wraps\n" +
		"                          onto the next line\n" +
		"  update|upgrade          Check for updates\n" +
		"  Weird                   not a command name\n" +
		"\nExamples:\n  claude agents\n"

	got := parseCommands([]byte(help))

	want := []string{"agents", "plugin", "plugins", "update", "upgrade"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseCommands() = %v, want %v", got, want)
	}
	if got := parseCommands([]byte("no commands here\n")); got == nil || len(got) != 0 {
		t.Fatalf("parseCommands() without a section = %#v, want an empty list", got)
	}
}

func TestSyncCore_KeepsThePreviousVersionAndRemovesOlder(t *testing.T) {
	dirs := xdg.Dirs{Data: t.TempDir()}
	core := filepath.Join(dirs.Data, "core")
	for _, name := range []string{"0.9.0", "1.0.0", "1.1.0", "1.3.0", "notes", ".sqd-unpack-1"} {
		if err := os.MkdirAll(filepath.Join(core, name, "plugins"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string][]byte{"squadrn-core/a": []byte("a")}
	in := syncInput{m: workspace.Machine{Dirs: dirs, Version: "1.2.0"}}

	pl := in.core(files)

	var deleted []string
	for _, c := range pl {
		if c.Action == state.ActionDelete {
			deleted = append(deleted, filepath.Base(c.Path))
		}
	}
	slices.Sort(deleted)
	if !reflect.DeepEqual(deleted, []string{"0.9.0", "1.0.0"}) {
		t.Fatalf("deleted = %v, want the versions older than 1.1.0", deleted)
	}
	if pl[0].Action != state.ActionCreate || pl[0].Path != filepath.Join(core, "1.2.0") {
		t.Fatalf("first change = %+v, want this version created", pl[0])
	}
	if err := pl.Apply(mustManifest(t), state.ApplyOptions{Stamp: testStamp}); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{"0.9.0": false, "1.0.0": false, "1.1.0": true, "1.3.0": true, "notes": true} {
		if _, err := os.Stat(filepath.Join(core, name)); (err == nil) != want {
			t.Errorf("core/%s exists = %v, want %v", name, err == nil, want)
		}
	}
	if !shim.CoreHolds(dirs, "1.2.0", files) {
		t.Error("this version's plugin not written")
	}
	if again := in.core(files); len(again) != 0 {
		t.Errorf("second plan = %+v, want nothing", again)
	}

	// A build without a version removes nothing.
	dev := syncInput{m: workspace.Machine{Dirs: dirs, Version: "dev"}}
	for _, c := range dev.core(files) {
		if c.Action == state.ActionDelete {
			t.Errorf("a dev build plans to delete %s", c.Path)
		}
	}
}

func TestSyncCore_ReplacesAStalePlugin(t *testing.T) {
	dirs := xdg.Dirs{Data: t.TempDir()}
	in := syncInput{m: workspace.Machine{Dirs: dirs, Version: "dev"}}
	old := map[string][]byte{"squadrn-core/hooks/hooks.json": []byte("old binary path")}
	if err := in.core(old).Apply(mustManifest(t), state.ApplyOptions{Stamp: testStamp}); err != nil {
		t.Fatal(err)
	}
	fresh := map[string][]byte{"squadrn-core/hooks/hooks.json": []byte("new binary path")}

	pl := in.core(fresh)

	if len(pl) != 1 || pl[0].Action != state.ActionModify {
		t.Fatalf("plan = %+v, want the folder replaced", pl)
	}
	if err := pl.Apply(mustManifest(t), state.ApplyOptions{Stamp: testStamp}); err != nil {
		t.Fatal(err)
	}
	if !shim.CoreHolds(dirs, "dev", fresh) {
		t.Error("plugin not replaced")
	}
}

func TestCheckAgents(t *testing.T) {
	newer := agenttest.Fake(t, "claude", `echo "9.0.0 (Claude Code)"`)
	tests := map[string]struct {
		find  func(string) (string, error)
		force bool
		code  string
	}{
		"untested":      {find: agenttest.Find(newer), code: "agent.version_untested"},
		"forced":        {find: agenttest.Find(newer), force: true},
		"not installed": {find: func(string) (string, error) { return "", os.ErrNotExist }},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			m := workspace.Machine{Profile: agenttest.Profile(t), Dirs: xdg.Dirs{Data: t.TempDir()},
				Version: "dev", Host: agent.Host{Find: tt.find}}

			_, err := checkAgents(context.Background(), m, tt.force)

			var me *msg.Error
			switch {
			case tt.code == "" && err != nil:
				t.Fatalf("checkAgents() = %v, want success", err)
			case tt.code != "" && (!errors.As(err, &me) || me.Code != tt.code):
				t.Fatalf("checkAgents() = %v, want %s", err, tt.code)
			}
		})
	}
}

var testStamp = time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)

func mustManifest(t *testing.T) *state.Manifest {
	t.Helper()
	m, err := state.LoadManifest(filepath.Join(t.TempDir(), "state"))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestSyncCache_KeepsTheListOfAnAgentWhoseHelpFailed(t *testing.T) {
	dirs := xdg.Dirs{State: t.TempDir()}
	path := filepath.Join(dirs.State, "agent-commands.json")
	if err := os.WriteFile(path, []byte(`{"claude":["old"],"codex":["exec","newtool"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	in := syncInput{m: workspace.Machine{Dirs: dirs}, commands: map[string][]string{"claude": {"agents"}}}

	c, ok := in.cache()
	if !ok {
		t.Fatal("no change planned")
	}
	if err := c.Do(); err != nil {
		t.Fatal(err)
	}

	got, _ := os.ReadFile(path)
	if string(got) != `{"claude":["agents"],"codex":["exec","newtool"]}`+"\n" {
		t.Fatalf("cache = %s", got)
	}
}
