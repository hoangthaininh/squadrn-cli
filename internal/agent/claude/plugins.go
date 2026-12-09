package claude

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
)

// CorePlugin is the id of the core plugin as Claude Code lists it when loaded from
// CLAUDE_CODE_PLUGIN_DIRS (Plugin loading: an @inline id carries the manifest name).
const CorePlugin = "squadrn-core@inline"

// PluginLoaded runs claude plugin list --json in the account's environment, which spends no
// tokens, and reports whether the plugin id is listed and not disabled. known is false when
// the output is not JSON: the shape of the list is not in the docs, so the reader only looks
// for an object or a string holding the id, and for signs around it that it did not load.
func (c *Claude) PluginLoaded(ctx context.Context, a profile.Account, id string) (loaded, known bool, err error) {
	path, err := c.host.Locate(c.Name())
	if err != nil {
		return false, false, err
	}
	out, code, err := c.host.Probe(ctx, path, []string{"plugin", "list", "--json"}, c.Env(a, profile.Workspace{}))
	if err != nil {
		return false, false, err
	}
	if code != 0 {
		return false, false, &agent.ExitError{Name: c.Name(), Code: code}
	}
	loaded, known = ListsPlugin(out, id)
	return loaded, known, nil
}

// ListsPlugin reads the JSON of claude plugin list for id; see PluginLoaded.
func ListsPlugin(out []byte, id string) (loaded, known bool) {
	var v any
	if err := json.Unmarshal(out, &v); err != nil {
		return false, false
	}
	_, loaded = find(v, id, 0)
	return loaded, true
}

// errorKeys name lists of plugins that did not load; an id under one is not loaded.
var errorKeys = []string{"error", "errors", "failed", "failures", "disabled", "blocked", "skipped"}

// loadedStates are the values of a "status" or "state" field that mean loaded.
var loadedStates = []string{"loaded", "enabled", "active", "ok"}

// find walks v for id, at most a few levels deep since the list is shallow, and reports
// whether it found it and whether the records around it say it loaded. The record holding
// the id decides, and every object on the way to it may veto: enabled false, an error, a
// status other than loaded, or a key naming failures.
func find(v any, id string, depth int) (found, loaded bool) {
	if depth > 4 {
		return false, false
	}
	switch x := v.(type) {
	case string:
		return x == id, x == id
	case []any:
		for _, e := range x {
			if found, loaded := find(e, id, depth+1); found {
				return true, loaded
			}
		}
	case map[string]any:
		if e, ok := x[id]; ok { // keyed by id
			m, _ := e.(map[string]any)
			return true, fine(x) && fine(m)
		}
		for _, e := range x {
			if s, ok := e.(string); ok && s == id {
				return true, fine(x)
			}
		}
		for _, k := range slices.Sorted(maps.Keys(x)) {
			if found, loaded := find(x[k], id, depth+1); found {
				return true, loaded && fine(x) && !slices.Contains(errorKeys, strings.ToLower(k))
			}
		}
	}
	return false, false
}

// fine reports whether a record says nothing against loading.
func fine(m map[string]any) bool {
	if enabled, ok := m["enabled"].(bool); ok && !enabled {
		return false
	}
	for _, k := range []string{"error", "errors"} {
		if e, ok := m[k]; ok && e != nil && e != "" && e != false {
			if list, ok := e.([]any); !ok || len(list) > 0 {
				return false
			}
		}
	}
	for _, k := range []string{"status", "state"} {
		if st, ok := m[k].(string); ok && !slices.Contains(loadedStates, strings.ToLower(st)) {
			return false
		}
	}
	return true
}
