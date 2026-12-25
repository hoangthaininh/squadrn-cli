package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

func everywhere(string) bool { return true }

// keyChanges is what the Claude adapter plans for a settings file: one change per key.
func keyChanges(path string, keys map[string]any) Plan {
	var pl Plan
	for _, name := range sortedKeys(keys) {
		v := keys[name]
		if list, ok := v.([]string); ok {
			for _, e := range list {
				pl = append(pl, Change{Action: ActionCreate, Path: path, JSONKey: name + "[]", Content: mustJSON(e), Mode: 0o600})
			}
			continue
		}
		pl = append(pl, Change{Action: ActionCreate, Path: path, JSONKey: name, Content: mustJSON(v), Mode: 0o600})
	}
	return pl
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	for i := range keys {
		for j := i + 1; j < len(keys); j++ {
			if keys[j] < keys[i] {
				keys[i], keys[j] = keys[j], keys[i]
			}
		}
	}
	return keys
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

var managedKeys = map[string]any{
	"permissions.deny":                         []string{"Read(.env*)", "Bash(git push -f *)"},
	"permissions.disableBypassPermissionsMode": "disable",
	"sandbox.enabled":                          true,
	"processWrapper":                           "/bin/squadrn internal launch",
}

type reconcileEnv struct {
	t        *testing.T
	stateDir string
	home     string
}

func newReconcileEnv(t *testing.T) reconcileEnv {
	t.Helper()
	root := t.TempDir()
	e := reconcileEnv{t: t, stateDir: filepath.Join(root, "state"), home: filepath.Join(root, "home")}
	if err := os.MkdirAll(e.home, 0o700); err != nil {
		t.Fatal(err)
	}
	return e
}

func (e reconcileEnv) path(rel string) string { return filepath.Join(e.home, rel) }

func (e reconcileEnv) write(rel, content string) {
	e.t.Helper()
	path := e.path(rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		e.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		e.t.Fatal(err)
	}
}

func (e reconcileEnv) manifest() *Manifest {
	e.t.Helper()
	m, err := LoadManifest(e.stateDir)
	if err != nil {
		e.t.Fatal(err)
	}
	return m
}

// sync reconciles desired against the disk and applies the result, as sync does.
func (e reconcileEnv) sync(desired Plan) (Plan, []Notice) {
	e.t.Helper()
	m := e.manifest()
	pl, notices, err := Reconcile(desired, m, everywhere)
	if err != nil {
		e.t.Fatal(err)
	}
	if err := pl.Apply(m, ApplyOptions{Stamp: stamp}); err != nil {
		e.t.Fatal(err)
	}
	return pl, notices
}

// replan reconciles again without applying.
func (e reconcileEnv) replan(desired Plan) (Plan, []Notice) {
	e.t.Helper()
	pl, notices, err := Reconcile(desired, e.manifest(), everywhere)
	if err != nil {
		e.t.Fatal(err)
	}
	return pl, notices
}

func (e reconcileEnv) doc(rel string) map[string]any {
	e.t.Helper()
	var v map[string]any
	if err := json.Unmarshal([]byte(content(e.t, e.path(rel))), &v); err != nil {
		e.t.Fatal(err)
	}
	return v
}

func TestReconcile_KeysFoldIntoOneChangeAndConverge(t *testing.T) {
	e := newReconcileEnv(t)
	desired := keyChanges(e.path("settings.json"), managedKeys)

	pl, notices := e.sync(desired)

	if len(pl) != 1 || pl[0].Action != ActionCreate || len(notices) != 0 {
		t.Fatalf("plan = %+v, notices = %v; want one create", pl, notices)
	}
	if got := pl[0].KeyLabel(); got != "permissions.deny, permissions.disableBypassPermissionsMode, processWrapper, sandbox.enabled" {
		t.Errorf("KeyLabel() = %q", got)
	}
	want := "{\n  \"permissions\": {\n    \"deny\": [\n      \"Read(.env*)\",\n      \"Bash(git push -f *)\"\n    ],\n" +
		"    \"disableBypassPermissionsMode\": \"disable\"\n  },\n  \"processWrapper\": \"/bin/squadrn internal launch\",\n" +
		"  \"sandbox\": {\n    \"enabled\": true\n  }\n}\n"
	if got := content(t, e.path("settings.json")); got != want {
		t.Errorf("settings.json =\n%s\nwant\n%s", got, want)
	}
	m := e.manifest()
	if len(m.Entries) != 5 {
		t.Fatalf("manifest has %d entries, want one per key and element: %+v", len(m.Entries), m.Entries)
	}
	for _, en := range m.Entries {
		if en.JSONKey == "" || en.Action != EntryCreated || en.Backup != "" {
			t.Errorf("entry %+v: want a created key entry and no whole-file entry", en)
		}
	}
	if _, ok := m.keyEntry(e.path("settings.json"), `permissions.deny["Read(.env*)"]`); !ok {
		t.Error("no entry for the deny element")
	}
	// INV-3
	if again, _ := e.replan(desired); len(again) != 0 {
		t.Fatalf("second plan = %+v, want empty", again)
	}
}

func TestReconcile_UserKeysAreNeverOverwritten(t *testing.T) {
	e := newReconcileEnv(t)
	// The user had their own values before squadrn, an element of their own, and a key
	// squadrn does not manage.
	e.write("settings.json", `{"sandbox":{"enabled":false},"permissions":{"deny":["Read(secret)"],
		"disableBypassPermissionsMode":"disable"},"model":"opus"}`)
	desired := keyChanges(e.path("settings.json"), managedKeys)

	_, notices := e.sync(desired)

	d := e.doc("settings.json")
	if d["sandbox"].(map[string]any)["enabled"] != false {
		t.Error("sync overwrote the user's sandbox.enabled")
	}
	if d["model"] != "opus" {
		t.Error("sync lost a key it does not manage")
	}
	deny := d["permissions"].(map[string]any)["deny"].([]any)
	if !reflect.DeepEqual(deny, []any{"Read(secret)", "Read(.env*)", "Bash(git push -f *)"}) {
		t.Errorf("deny = %v, want the user's element first and squadrn's added", deny)
	}
	if !reflect.DeepEqual(notices, []Notice{{Path: e.path("settings.json"), Key: "sandbox.enabled"}}) {
		t.Errorf("notices = %+v, want sandbox.enabled kept", notices)
	}
	m := e.manifest()
	if _, ok := m.keyEntry(e.path("settings.json"), "permissions.disableBypassPermissionsMode"); ok {
		t.Error("a value the user already had became squadrn's: uninstall would remove it")
	}
	if _, ok := m.keyEntry(e.path("settings.json"), "sandbox.enabled"); ok {
		t.Error("a kept key is in the manifest")
	}
}

func TestReconcile_KeysChangedAfterSyncAreKept(t *testing.T) {
	e := newReconcileEnv(t)
	path := e.path("settings.json")
	desired := keyChanges(path, managedKeys)
	e.sync(desired)
	// The user turns the sandbox off and drops one deny rule.
	d := e.doc("settings.json")
	d["sandbox"].(map[string]any)["enabled"] = false
	d["permissions"].(map[string]any)["deny"] = []any{"Read(.env*)"}
	e.write("settings.json", string(mustJSON(d)))

	pl, notices := e.replan(desired)

	if len(pl) != 0 {
		t.Fatalf("plan = %+v, want nothing: both edits are the user's", pl)
	}
	want := []Notice{{Path: path, Key: `permissions.deny["Bash(git push -f *)"]`}, {Path: path, Key: "sandbox.enabled"}}
	if !reflect.DeepEqual(notices, want) {
		t.Errorf("notices = %+v, want %+v", notices, want)
	}
}

func TestReconcile_ManagedValueFollowsTheProfile(t *testing.T) {
	e := newReconcileEnv(t)
	path := e.path("settings.json")
	e.sync(keyChanges(path, managedKeys))
	moved := map[string]any{}
	for k, v := range managedKeys {
		moved[k] = v
	}
	moved["processWrapper"] = "/opt/bin/squadrn internal launch"

	pl, notices := e.sync(keyChanges(path, moved))

	if len(pl) != 1 || pl[0].Action != ActionModify || pl[0].KeyLabel() != "processWrapper" || len(notices) != 0 {
		t.Fatalf("plan = %+v, notices = %v; want processWrapper modified", pl, notices)
	}
	if e.doc("settings.json")["processWrapper"] != "/opt/bin/squadrn internal launch" {
		t.Error("processWrapper not updated")
	}
}

func TestReconcile_DroppedKeysAreRemovedOnlyIfUnchanged(t *testing.T) {
	e := newReconcileEnv(t)
	path := e.path("settings.json")
	withHelper := map[string]any{"apiKeyHelper": "/bin/squadrn internal secret-resolve a", "sandbox.enabled": true, //nolint:gosec // a command line, not a secret
		"permissions.deny": []string{"Read(.env*)"}}
	e.sync(keyChanges(path, withHelper))
	d := e.doc("settings.json")
	d["sandbox"] = map[string]any{"enabled": true, "autoAllow": true} // the user adds a key next to ours
	e.write("settings.json", string(mustJSON(d)))

	// The account leaves the profile: nothing is desired for this file any more.
	pl, notices := e.sync(nil)

	if len(pl) != 1 || pl[0].Action != ActionModify || len(notices) != 0 {
		t.Fatalf("plan = %+v, notices = %v", pl, notices)
	}
	if got := e.doc("settings.json"); !reflect.DeepEqual(got, map[string]any{"sandbox": map[string]any{"autoAllow": true}}) {
		t.Errorf("settings.json = %v, want only the user's key left", got)
	}
	if n := len(e.manifest().Entries); n != 0 {
		t.Errorf("manifest keeps %d entries, want none", n)
	}
}

func TestReconcile_InvalidJSONStopsBeforeWriting(t *testing.T) {
	e := newReconcileEnv(t)
	e.write("settings.json", `{"permissions": `)

	_, _, err := Reconcile(keyChanges(e.path("settings.json"), managedKeys), e.manifest(), everywhere)

	var me *msg.Error
	if !errors.As(err, &me) || me.Code != "config.invalid" {
		t.Fatalf("Reconcile() error = %v, want config.invalid", err)
	}
}

func TestReconcile_ShapeTheUserOwnsIsKept(t *testing.T) {
	e := newReconcileEnv(t)
	e.write("settings.json", `{"permissions":"strict","sandbox":{"enabled":true}}`)

	pl, notices := e.replan(keyChanges(e.path("settings.json"), map[string]any{
		"permissions.deny": []string{"Read(.env*)"}, "sandbox.enabled": true}))

	if len(pl) != 0 {
		t.Fatalf("plan = %+v, want nothing", pl)
	}
	if len(notices) != 1 || notices[0].Key != `permissions.deny["Read(.env*)"]` {
		t.Errorf("notices = %+v", notices)
	}
}

func TestReconcile_GeneratedFileEditedIsReplacedWithBackup(t *testing.T) {
	e := newReconcileEnv(t)
	path := e.path("agents/Explore.md")
	desired := Plan{{Action: ActionCreate, Path: path, Content: []byte("v1"), Mode: 0o600}}
	e.sync(desired)
	e.write("agents/Explore.md", "user edit")

	pl, notices := e.sync(desired)

	if len(pl) != 1 || pl[0].Action != ActionModify {
		t.Fatalf("plan = %+v", pl)
	}
	if !reflect.DeepEqual(notices, []Notice{{Path: path, Replaced: true}}) {
		t.Errorf("notices = %+v, want replaced", notices)
	}
	if content(t, path) != "v1" {
		t.Error("file not regenerated")
	}
	en := e.manifest().entry(path)
	if en.Action != EntryCreated {
		t.Errorf("entry = %+v, want still created", en)
	}
	backup := filepath.Join(e.stateDir, backupsDir, stamp.UTC().Format(stampLayout), path[1:])
	if content(t, backup) != "user edit" {
		t.Errorf("backup = %q, want the user's edit", content(t, backup))
	}
}

const configSeed = "# Managed by squadrn. Regenerate with: sqd sync\nmodel = \"m1\"   # tier\nmode  = \"safe\"\n\n[agents]\nfast = \"f1\"\n"

func configPlan(path, model string) Plan {
	seed := []byte(strings.Replace(configSeed, "m1", model, 1))
	var pl Plan
	for _, k := range [][2]string{{"model", `"` + model + `"`}, {"mode", `"safe"`}, {"agents.fast", `"f1"`}} {
		pl = append(pl, Change{Action: ActionCreate, Path: path, JSONKey: k[0], Content: []byte(k[1]), Seed: seed, Mode: 0o600})
	}
	return pl
}

const agentState = "\n[projects.\"/x\"]\ntrust_level = \"trusted\"\n"

// A TOML file an agent writes into too: squadrn creates it whole, then changes only its keys.
func TestReconcile_TOMLKeysNextToTheAgents(t *testing.T) {
	e := newReconcileEnv(t)
	path := e.path("config.toml")
	e.sync(configPlan(path, "m1"))
	if content(t, path) != configSeed {
		t.Fatalf("created:\n%s", content(t, path))
	}
	if pl, notices := e.replan(configPlan(path, "m1")); len(pl) != 0 || len(notices) != 0 {
		t.Fatalf("second plan = %+v, %+v; want none", pl, notices)
	}
	e.write("config.toml", configSeed+agentState)
	if pl, notices := e.sync(configPlan(path, "m2")); len(pl) != 1 || len(notices) != 0 || pl[0].KeyLabel() != "model" {
		t.Fatalf("plan = %+v, notices = %+v", pl, notices)
	}
	if want := strings.Replace(configSeed, "m1", "m2", 1) + agentState; content(t, path) != want {
		t.Errorf("got:\n%s\nwant:\n%s", content(t, path), want)
	}

	// A value the user set stays theirs, and the other keys still follow.
	e.write("config.toml", strings.Replace(content(t, path), `"m2"`, `"mine"`, 1))
	if pl, notices := e.replan(configPlan(path, "m3")); len(pl) != 0 || !reflect.DeepEqual(notices, []Notice{{Path: path, Key: "model"}}) {
		t.Errorf("plan = %+v, notices = %+v; want model kept", pl, notices)
	}

	// Uninstall leaves the agent's part and the user's value.
	e.sync(nil)
	if want := "model = \"mine\"   # tier\n" + agentState; content(t, path) != want {
		t.Errorf("after cleanup:\n%s\nwant:\n%s", content(t, path), want)
	}
}

func TestReconcile_TOMLFileOfOnlyOurKeysIsDeleted(t *testing.T) {
	e := newReconcileEnv(t)
	path := e.path("config.toml")
	e.sync(configPlan(path, "m1"))
	if pl, _ := e.sync(nil); len(pl) != 1 || pl[0].Action != ActionDelete {
		t.Errorf("plan = %+v, want a delete", pl)
	}
	if len(e.manifest().Entries) != 0 {
		t.Errorf("entries left: %+v", e.manifest().Entries)
	}
}

// A machine set up by a version that wrote the file whole: the manifest has one entry for it.
func TestReconcile_TOMLFileOnceWrittenWhole(t *testing.T) {
	for _, tt := range []struct{ name, disk, want string }{
		{"as written", configSeed, strings.Replace(configSeed, "m1", "m2", 1)},
		{"with the agent's state", configSeed + agentState, strings.Replace(configSeed, "m1", "m2", 1) + agentState},
		{"with the user's edit", strings.Replace(configSeed, "m1", "mine", 1) + agentState, strings.Replace(configSeed, "m1", "mine", 1) + agentState},
		{"without a model yet", strings.Replace(configSeed, "model = \"m1\"   # tier\n", "", 1) + agentState,
			strings.Replace(configSeed, "model = \"m1\"   # tier", "model = \"m2\"", 1) + agentState},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e := newReconcileEnv(t)
			path := e.path("config.toml")
			old := configSeed
			if !strings.Contains(tt.disk, "model") {
				old = strings.TrimSuffix(tt.disk, agentState)
			}
			e.sync(Plan{{Action: ActionCreate, Path: path, Content: []byte(old), Mode: 0o600}})
			e.write("config.toml", tt.disk)
			e.sync(configPlan(path, "m2"))
			if content(t, path) != tt.want {
				t.Errorf("got:\n%s\nwant:\n%s", content(t, path), tt.want)
			}
			for _, entry := range e.manifest().Entries {
				if entry.JSONKey == "" {
					t.Errorf("the whole-file entry is still there: %+v", entry)
				}
			}
		})
	}
}

func TestReconcile_BrokenTOMLIsKept(t *testing.T) {
	e := newReconcileEnv(t)
	path := e.path("config.toml")
	e.sync(configPlan(path, "m1"))
	e.write("config.toml", "model = \n")
	if pl, notices := e.replan(configPlan(path, "m2")); len(pl) != 0 || !reflect.DeepEqual(notices, []Notice{{Path: path}}) {
		t.Errorf("plan = %+v, notices = %+v; want kept", pl, notices)
	}
}

func TestReconcile_CleanupDeletesCreatedAndRestoresModified(t *testing.T) {
	e := newReconcileEnv(t)
	e.write("AGENTS.md", "the user's own") // squadrn replaces it, keeping a backup
	created, modified, edited := e.path("agents/Explore.md"), e.path("AGENTS.md"), e.path("agents/old.md")
	desired := Plan{
		{Action: ActionCreate, Path: created, Content: []byte("explore")},
		{Action: ActionCreate, Path: modified, Content: []byte("profile's")},
		{Action: ActionCreate, Path: edited, Content: []byte("old")},
	}
	e.sync(desired)
	e.write("agents/old.md", "changed by the user")

	pl, notices := e.sync(nil)

	if len(pl) != 2 {
		t.Fatalf("plan = %+v", pl)
	}
	if _, err := os.Lstat(created); !errors.Is(err, os.ErrNotExist) {
		t.Error("created file not deleted")
	}
	if content(t, modified) != "the user's own" {
		t.Errorf("AGENTS.md = %q, want the user's original back", content(t, modified))
	}
	if content(t, edited) != "changed by the user" || !reflect.DeepEqual(notices, []Notice{{Path: edited}}) {
		t.Errorf("edited file: %q, notices %+v", content(t, edited), notices)
	}
	if again, _ := e.replan(nil); len(again) != 0 {
		t.Fatalf("plan after cleanup = %+v, want empty", again)
	}
	m := e.manifest()
	if m.index(modified) >= 0 || m.index(created) >= 0 {
		t.Errorf("manifest still tracks undone files: %+v", m.Entries)
	}
}

func TestReconcile_CleanupStaysInScope(t *testing.T) {
	e := newReconcileEnv(t)
	inside, outside := e.path("data/a.md"), e.path("rc/zshrc")
	e.sync(Plan{{Action: ActionCreate, Path: inside, Content: []byte("a")}, {Action: ActionCreate, Path: outside, Content: []byte("b")}})

	pl, _, err := Reconcile(nil, e.manifest(), func(p string) bool { return p == inside })
	if err != nil {
		t.Fatal(err)
	}

	if len(pl) != 1 || pl[0].Path != inside || pl[0].Action != ActionDelete {
		t.Fatalf("plan = %+v, want only %s deleted", pl, inside)
	}
}

func TestReconcile_Links(t *testing.T) {
	e := newReconcileEnv(t)
	path := e.path("acct/ide")
	desired := Plan{{Action: ActionCreate, Path: path, Symlink: e.path(".claude/ide")}}

	pl, _ := e.sync(desired)

	if len(pl) != 1 || pl[0].Action != ActionCreate {
		t.Fatalf("plan = %+v", pl)
	}
	if target, err := os.Readlink(path); err != nil || target != e.path(".claude/ide") {
		t.Fatalf("link = %q, %v", target, err)
	}
	if en := e.manifest().entry(path); en.After != linkHash(e.path(".claude/ide")) {
		t.Errorf("entry = %+v", en)
	}
	if again, _ := e.replan(desired); len(again) != 0 {
		t.Fatalf("second plan = %+v", again)
	}

	// Pointed elsewhere, it is put back; a folder there is kept.
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/elsewhere", path); err != nil {
		t.Fatal(err)
	}
	if pl, notices := e.replan(desired); len(pl) != 1 || pl[0].Action != ActionModify || len(notices) != 1 || !notices[0].Replaced {
		t.Fatalf("retarget: plan = %+v, notices = %+v", pl, notices)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if pl, notices := e.replan(desired); len(pl) != 0 || len(notices) != 1 || notices[0].Replaced {
		t.Fatalf("folder: plan = %+v, notices = %+v", pl, notices)
	}
}

func TestReconcile_CleanupRemovesLink(t *testing.T) {
	e := newReconcileEnv(t)
	path := e.path("acct/ide")
	e.sync(Plan{{Action: ActionCreate, Path: path, Symlink: "/target"}})

	pl, _ := e.sync(nil)

	if len(pl) != 1 || pl[0].Action != ActionDelete {
		t.Fatalf("plan = %+v", pl)
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Error("link not removed")
	}
}

func TestApply_DoChangesRunInOrderOutsideTheJournal(t *testing.T) {
	e := newReconcileEnv(t)
	var order []string
	file := e.path("a")
	pl := Plan{
		{Action: ActionCreate, Path: e.path("core"), Do: func() error {
			order = append(order, "do")
			if _, err := os.Lstat(file); err == nil {
				return errors.New("ran after the file")
			}
			return nil
		}},
		{Action: ActionCreate, Path: file, Content: []byte("x")},
	}
	if err := pl.Apply(e.manifest(), ApplyOptions{Stamp: stamp}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(order, []string{"do"}) || len(e.manifest().Entries) != 1 {
		t.Fatalf("order = %v, entries = %+v", order, e.manifest().Entries)
	}
}

func TestApply_StopsAtStepBoundaryWhenDone(t *testing.T) {
	e := newReconcileEnv(t)
	done := make(chan struct{})
	pl := Plan{
		{Action: ActionCreate, Path: e.path("a"), Do: func() error { close(done); return nil }},
		{Action: ActionCreate, Path: e.path("b"), Content: []byte("b")},
	}

	err := pl.Apply(e.manifest(), ApplyOptions{Stamp: stamp, Done: done})

	if !errors.Is(err, ErrInterrupted) {
		t.Fatalf("Apply() = %v, want ErrInterrupted", err)
	}
	if _, err := os.Lstat(e.path("b")); !errors.Is(err, os.ErrNotExist) {
		t.Error("Apply went on after Done closed")
	}
	if _, err := os.Lstat(filepath.Join(e.stateDir, journalFile)); !errors.Is(err, os.ErrNotExist) {
		t.Error("journal left after an interruption")
	}
}

// INV-7 over a sync-shaped plan: keys of a settings file, a link, a generated file, a Do
// change and a cleanup delete. A crash at any point leaves every path old or new; Recover
// finishes it, and the next plan is empty.
func TestApply_INV7_SyncPlanCrashAtEachStep(t *testing.T) {
	setup := func(t *testing.T) (reconcileEnv, Plan, func() Plan) {
		e := newReconcileEnv(t)
		e.write("settings.json", `{"model":"opus"}`)
		old := e.path("agents/old.md")
		e.sync(Plan{{Action: ActionCreate, Path: old, Content: []byte("old")}})
		core := e.path("core/1")
		desired := Plan{
			{Action: ActionCreate, Path: core, Do: func() error {
				if err := os.MkdirAll(filepath.Dir(core), 0o700); err != nil {
					return err
				}
				return WriteAtomic(core, []byte("plugin"), 0o600)
			}},
			{Action: ActionCreate, Path: e.path("acct/ide"), Symlink: "/home/.claude/ide"},
			{Action: ActionCreate, Path: e.path("agents/Explore.md"), Content: []byte("explore")},
		}
		desired = append(desired, keyChanges(e.path("settings.json"), managedKeys)...)
		pl, _, err := Reconcile(desired, e.manifest(), everywhere)
		if err != nil {
			t.Fatal(err)
		}
		pl.SortBy(func(c Change) int {
			if c.Do != nil {
				return 0
			}
			return 1
		})
		replan := func() Plan {
			// a Do change is repeated by every plan whose caller finds it undone
			again := desired[1:]
			if _, err := os.Lstat(core); err != nil {
				again = desired
			}
			p, _ := e.replan(again)
			return p
		}
		return e, pl, replan
	}

	var points []string
	{
		e, pl, _ := setup(t)
		if err := pl.apply(e.manifest(), ApplyOptions{Stamp: stamp}, func(s string) error {
			points = append(points, s)
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	if len(points) < 7 {
		t.Fatalf("only %d crash points: %v", len(points), points)
	}
	crash := errors.New("crash")
	for i := range points {
		t.Run(fmt.Sprintf("%02d_%s", i, filepath.Base(points[i])), func(t *testing.T) {
			t.Parallel() // each crash point runs on its own environment
			e, pl, replan := setup(t)
			n := 0
			err := pl.apply(e.manifest(), ApplyOptions{Stamp: stamp}, func(string) error {
				if n == i {
					return crash
				}
				n++
				return nil
			})
			if !errors.Is(err, crash) {
				t.Fatalf("apply() = %v", err)
			}
			if _, err := parseDoc([]byte(content(t, e.path("settings.json")))); err != nil {
				t.Fatalf("settings.json half written: %v", err)
			}
			if _, err := Recover(e.stateDir, e.manifest()); err != nil {
				t.Fatal(err)
			}
			if again := replan(); len(again) != 0 {
				// The Do change is not journaled: the next plan repeats it, nothing else.
				if len(again) != 1 || again[0].Do == nil {
					t.Fatalf("plan after Recover = %+v, want empty", again)
				}
			}
			m := e.manifest()
			if _, ok := m.keyEntry(e.path("settings.json"), "processWrapper"); !ok && content(t, e.path("settings.json")) != `{"model":"opus"}` {
				t.Error("keys written but not recorded: uninstall would leave them")
			}
		})
	}
}

// Recover after a crash and an agent's rewrite of the settings file still records the keys
// squadrn wrote.
func TestRecover_KeysSurviveARewriteAfterTheCrash(t *testing.T) {
	e := newReconcileEnv(t)
	path := e.path("settings.json")
	pl, _, err := Reconcile(keyChanges(path, managedKeys), e.manifest(), everywhere)
	if err != nil {
		t.Fatal(err)
	}
	crash := errors.New("crash")
	if err := pl.apply(e.manifest(), ApplyOptions{Stamp: stamp}, func(s string) error {
		if s == "write:"+path {
			return crash
		}
		return nil
	}); !errors.Is(err, crash) {
		t.Fatal(err)
	}
	d := e.doc("settings.json")
	d["model"] = "opus" // /model saves a default
	e.write("settings.json", string(mustJSON(d)))

	report, err := Recover(e.stateDir, e.manifest())

	if err != nil || len(report.Conflicts) != 1 {
		t.Fatalf("Recover() = %+v, %v", report, err)
	}
	if n := len(e.manifest().Entries); n != 5 {
		t.Fatalf("manifest has %d entries, want the 5 keys squadrn wrote", n)
	}
}

// INV-5: the manifest holds enough to put the home back. Undoing everything it records, the
// way Reconcile cleans up when nothing is desired, leaves every file the user had as it was;
// a settings file squadrn merged into comes back as the same JSON value, since sync
// rewrites its layout (ADR 0021). Folders squadrn made may stay, empty.
func TestReconcile_INV5_UndoingTheManifestRestoresHome(t *testing.T) {
	e := newReconcileEnv(t)
	e.write("acct/settings.json", `{"model": "opus", "permissions": {"deny": ["Read(secret)"]}}`)
	e.write("acct/AGENTS.md", "the user's own")
	e.write(".agents/skills/mine/SKILL.md", "theirs")
	before := snapshot(t, e.home)
	desired := Plan{
		{Action: ActionCreate, Path: e.path("acct/agents/Explore.md"), Content: []byte("explore")},
		{Action: ActionCreate, Path: e.path("acct/AGENTS.md"), Content: []byte("profile's")},
		{Action: ActionCreate, Path: e.path("acct/ide"), Symlink: e.path(".claude/ide")},
		{Action: ActionCreate, Path: e.path(".agents/skills/squadrn-handoff/SKILL.md"), Content: []byte("skill")},
	}
	desired = append(desired, keyChanges(e.path("acct/settings.json"), managedKeys)...)
	e.sync(desired)
	if reflect.DeepEqual(snapshot(t, e.home), before) {
		t.Fatal("sync changed nothing")
	}

	e.sync(nil)

	after := snapshot(t, e.home)
	for path, want := range before {
		got, ok := after[path]
		switch {
		case !ok:
			t.Errorf("%s is gone", path)
		case filepath.Base(path) == "settings.json":
			var a, b any
			_ = json.Unmarshal([]byte(got), &a)
			_ = json.Unmarshal([]byte(want), &b)
			if !reflect.DeepEqual(a, b) {
				t.Errorf("%s = %s, want the JSON value of %s", path, got, want)
			}
		case got != want:
			t.Errorf("%s = %q, want %q", path, got, want)
		}
	}
	for path := range after {
		if _, ok := before[path]; !ok {
			t.Errorf("%s is left behind", path)
		}
	}
}

// snapshot maps every file and link under root to its content or "-> target".
func snapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if d.Type()&os.ModeSymlink != 0 {
			target, err := os.Readlink(path)
			files[path] = "-> " + target
			return err
		}
		b, err := os.ReadFile(path) //nolint:gosec // a test's own temporary tree
		files[path] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// A managed key the user deleted, once nothing desires it, is forgotten: when the profile
// wants it again, sync writes it instead of reporting it as the user's.
func TestReconcile_ForgetsKeysAlreadyGone(t *testing.T) {
	e := newReconcileEnv(t)
	path := e.path("settings.json")
	helper := map[string]any{"apiKeyHelper": "/bin/squadrn internal secret-resolve a"} //nolint:gosec // a command line
	e.sync(keyChanges(path, helper))
	e.write("settings.json", `{}`)

	m := e.manifest()
	pl, _, err := Reconcile(nil, m, everywhere)
	if err != nil || len(pl) != 0 {
		t.Fatalf("Reconcile() = %+v, %v; want nothing to write", pl, err)
	}
	if len(m.Entries) != 0 {
		t.Fatalf("entries = %+v, want the gone key forgotten", m.Entries)
	}
	if err := m.Save(); err != nil {
		t.Fatal(err)
	}

	pl, notices := e.sync(keyChanges(path, helper))

	if len(pl) != 1 || len(notices) != 0 || e.doc("settings.json")["apiKeyHelper"] == nil {
		t.Fatalf("plan = %+v, notices = %+v; want apiKeyHelper written again", pl, notices)
	}
}

func TestApply_MergedKeysTakeNoBackup(t *testing.T) {
	e := newReconcileEnv(t)
	e.write("settings.json", `{"model":"opus"}`)

	e.sync(keyChanges(e.path("settings.json"), managedKeys))

	if _, err := os.Stat(filepath.Join(e.stateDir, backupsDir)); !errors.Is(err, os.ErrNotExist) {
		t.Error("a merge of keys left a backup nothing points to")
	}
}

func TestApply_DoChangesCountAsWrites(t *testing.T) {
	e := newReconcileEnv(t)
	before := Writes()
	pl := Plan{{Action: ActionCreate, Path: e.path("x"), Do: func() error { return nil }}}
	if err := pl.Apply(e.manifest(), ApplyOptions{Stamp: stamp}); err != nil {
		t.Fatal(err)
	}
	if Writes() == before {
		t.Error("a Do change did not count, so a cancel would say nothing changed")
	}
}

func TestReconcile_InvalidJSONReasonIsFromTheCatalog(t *testing.T) {
	for content, want := range map[string]string{
		`{"a": }`:  "invalid JSON at byte 7",
		`{"a": 1`:  "the JSON ends too early",
		`{} {}`:    "data follows the JSON value",
		`["list"]`: "the file is not a JSON object",
	} {
		e := newReconcileEnv(t)
		e.write("settings.json", content)
		_, _, err := Reconcile(keyChanges(e.path("settings.json"), managedKeys), e.manifest(), everywhere)
		var me *msg.Error
		if !errors.As(err, &me) || me.Args["reason"] != want {
			t.Errorf("%s: error = %v, want reason %q", content, err, want)
		}
	}
}

// A save between the plan and Apply, such as /model while the user reads the plan, stops
// Apply before it writes: the merged document was built from the older content.
func TestApply_RefusesAPathChangedSinceThePlan(t *testing.T) {
	for name, setup := range map[string]string{"existing": `{"model":"opus"}`, "new": ""} {
		t.Run(name, func(t *testing.T) {
			e := newReconcileEnv(t)
			if setup != "" {
				e.write("settings.json", setup)
			}
			m := e.manifest()
			pl, _, err := Reconcile(keyChanges(e.path("settings.json"), managedKeys), m, everywhere)
			if err != nil {
				t.Fatal(err)
			}
			e.write("settings.json", `{"model":"sonnet"}`)

			err = pl.Apply(m, ApplyOptions{Stamp: stamp})

			var me *msg.Error
			if !errors.As(err, &me) || me.Code != "state.file_changed" {
				t.Fatalf("Apply() = %v, want state.file_changed", err)
			}
			if content(t, e.path("settings.json")) != `{"model":"sonnet"}` {
				t.Error("Apply overwrote the save made after the plan")
			}
		})
	}
}

// A file that held only squadrn's keys goes when they all go, instead of staying as {}.
func TestReconcile_CleanupDeletesAnEmptiedSettingsFile(t *testing.T) {
	e := newReconcileEnv(t)
	path := e.path("settings.json")
	e.sync(keyChanges(path, managedKeys))

	pl, notices := e.sync(nil)

	if len(pl) != 1 || pl[0].Action != ActionDelete || len(notices) != 0 {
		t.Fatalf("plan = %+v, notices = %v", pl, notices)
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("settings.json is still there: %v", err)
	}
	if n := len(e.manifest().Entries); n != 0 {
		t.Errorf("manifest keeps %d entries, want none", n)
	}
}

// Cleanup alone, as at uninstall, keeps a settings file it cannot edit, with a notice,
// rather than failing the whole plan; a sync that wants keys there still stops.
func TestReconcile_CleanupKeepsALinkOrBrokenFile(t *testing.T) {
	for _, tt := range []struct {
		name      string
		breakFile func(e reconcileEnv, path string)
	}{
		{"not JSON", func(e reconcileEnv, _ string) { e.write("settings.json", `{"permissions": `) }},
		{"a link", func(e reconcileEnv, path string) {
			e.write("elsewhere.json", "{}")
			if err := os.Remove(path); err != nil {
				e.t.Fatal(err)
			}
			if err := os.Symlink(e.path("elsewhere.json"), path); err != nil {
				e.t.Fatal(err)
			}
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e := newReconcileEnv(t)
			path := e.path("settings.json")
			e.sync(keyChanges(path, managedKeys))
			tt.breakFile(e, path)

			pl, notices, err := Reconcile(nil, e.manifest(), everywhere)

			if err != nil || len(pl) != 0 || len(notices) != 1 || notices[0].Path != path || notices[0].Key != "" {
				t.Fatalf("Reconcile() = %+v, %v, %v", pl, notices, err)
			}
			if _, _, err := Reconcile(keyChanges(path, managedKeys), e.manifest(), everywhere); err == nil {
				t.Fatal("a sync that wants keys in the file went on")
			}
		})
	}
}

// A key squadrn only offers (Preserve) is written when missing, follows squadrn's value while
// it holds it, and is left alone without a notice once the user has their own.
func TestReconcile_OfferedKeyYieldsToTheUser(t *testing.T) {
	path := func(e reconcileEnv) string { return e.path("settings.json") }
	offer := func(e reconcileEnv, value string) Plan {
		return Plan{{Action: ActionCreate, Path: path(e), JSONKey: "statusLine", Content: mustJSON(map[string]string{"command": value}),
			Mode: 0o600, Preserve: true}}
	}

	t.Run("user's own", func(t *testing.T) {
		e := newReconcileEnv(t)
		e.write("settings.json", `{"statusLine":{"command":"mine"}}`)
		pl, notices := e.sync(offer(e, "/bin/squadrn statusline"))
		if len(pl) != 0 || len(notices) != 0 {
			t.Fatalf("plan = %+v, notices = %v; want nothing", pl, notices)
		}
		if _, ok := e.manifest().keyEntry(path(e), "statusLine"); ok {
			t.Error("the user's statusLine became squadrn's")
		}
	})

	t.Run("added, moved, then taken over", func(t *testing.T) {
		e := newReconcileEnv(t)
		e.sync(offer(e, "/bin/squadrn statusline"))
		if got := e.doc("settings.json")["statusLine"].(map[string]any)["command"]; got != "/bin/squadrn statusline" {
			t.Fatalf("statusLine.command = %v", got)
		}
		e.sync(offer(e, "/opt/squadrn statusline"))
		if got := e.doc("settings.json")["statusLine"].(map[string]any)["command"]; got != "/opt/squadrn statusline" {
			t.Fatalf("statusLine.command = %v, want it to follow the binary", got)
		}
		e.write("settings.json", `{"statusLine":{"command":"mine"}}`)
		if pl, notices := e.replan(offer(e, "/opt/squadrn statusline")); len(pl) != 0 || len(notices) != 0 {
			t.Fatalf("plan = %+v, notices = %v; want the user's value left quietly", pl, notices)
		}
		e.write("settings.json", `{}`)
		if pl, notices := e.replan(offer(e, "/opt/squadrn statusline")); len(pl) != 0 || len(notices) != 0 {
			t.Fatalf("plan = %+v, notices = %v; want a removed key to stay removed", pl, notices)
		}
	})
}

// Claude Code writes its own settings, also while sync plans. A save after Reconcile read the
// file must stop Apply: the planned content does not hold it, and merged keys have no backup.
func TestReconcile_SaveWhilePlanningStopsApply(t *testing.T) {
	for name, desired := range map[string]func(path string) Plan{
		"keys": func(path string) Plan { return keyChanges(path, managedKeys) },
		"file": func(path string) Plan {
			return Plan{{Action: ActionCreate, Path: path, Content: []byte("{}\n"), Mode: 0o600}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := newReconcileEnv(t)
			path := e.path("settings.json")
			if err := os.WriteFile(path, []byte(`{"theme": "dark"}`), 0o600); err != nil {
				t.Fatal(err)
			}
			m := e.manifest()
			other := e.path("other")
			m.Entries = append(m.Entries, Entry{Path: other, Action: EntryCreated, After: hashOf(nil)})
			saved := `{"theme": "light"}`
			// Reconcile asks for the scope of a plain entry after it read the desired files.
			scope := func(p string) bool {
				if p == other {
					if err := os.WriteFile(path, []byte(saved), 0o600); err != nil {
						t.Fatal(err)
					}
				}
				return true
			}
			pl, _, err := Reconcile(desired(path), m, scope)
			if err != nil {
				t.Fatal(err)
			}
			err = pl.Apply(m, ApplyOptions{Stamp: stamp})
			var e2 *msg.Error
			if !errors.As(err, &e2) || e2.Code != "state.file_changed" {
				t.Errorf("Apply() error = %v, want state.file_changed", err)
			}
			if got, _ := os.ReadFile(path); string(got) != saved {
				t.Errorf("the save was lost: %s", got)
			}
		})
	}
}
