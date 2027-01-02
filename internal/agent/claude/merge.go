package claude

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"slices"
	"sort"
	"strings"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
)

// Merged is the settings of a user's own --settings together with a workspace's layer. Claude Code
// keeps only the last --settings it is given, so a session gets one file with both (ADR 0087).
type Merged struct {
	Settings []byte
	// Env is the env of the user's settings. It goes into the environment of the session, not into
	// Settings, which squadrn writes to a file: it may hold a secret (INV-6).
	Env []agent.EnvVar
	// Kept names the user's keys that lost to a rule of the workspace, sorted.
	Kept []string
	// Identity is the first of the user's keys that picks who a session runs as, "" for none. The
	// workspace's account does that, so such settings are not for a session of it.
	Identity string
}

// errNotObject means settings that are not one JSON object.
var errNotObject = errors.New("not a JSON object")

// ownRules are settings that only the account or the workspace sets, with the value a session has
// when the layer says nothing.
var ownRules = map[string]any{
	"disableAllHooks":             false,
	"processWrapper":              nil,
	"crossSessionInbound":         "refuse",
	"isolatePeerMachines":         true,
	"disableDeepLinkRegistration": "disable",
}

// MergeSettings adds the user's settings to layer. The user's value wins and lists are joined,
// except for the workspace's rules: there the layer's value stays and its lists only grow. vars are
// the variables squadrn sets or unsets for the account, which the user's env may not name.
func MergeSettings(layer, user []byte, vars []agent.EnvVar) (Merged, error) {
	base, err := settingsObject(layer)
	if err != nil {
		return Merged{}, err
	}
	add, err := settingsObject(user)
	if err != nil {
		return Merged{}, err
	}
	var m Merged
	if _, ok := add["apiKeyHelper"]; ok {
		m.Identity = "apiKeyHelper"
		return m, nil
	}
	env, _ := add["env"].(map[string]any)
	delete(add, "env")
	delete(add, "$schema")
	for _, name := range sortedNames(env) {
		ours := slices.ContainsFunc(vars, func(v agent.EnvVar) bool { return v.Name == name })
		switch {
		case name == pluginDirsVar || strings.HasPrefix(name, "SQUADRN_"):
			m.Kept = append(m.Kept, "env."+name)
		case ours:
			m.Identity = "env." + name
			return m, nil
		case env[name] != nil:
			m.Env = append(m.Env, agent.Set(name, fmt.Sprint(env[name])))
		}
	}
	for key, normal := range ownRules {
		value, given := add[key]
		if !given {
			continue
		}
		delete(add, key)
		if own, ok := base[key]; ok {
			normal = own
		}
		if !reflect.DeepEqual(value, normal) {
			m.Kept = append(m.Kept, key)
		}
	}
	m.addAll(base, add, "")
	slices.Sort(m.Kept)
	m.Settings = marshal(base, true)
	return m, nil
}

// rule reports whether the value at path is one of the workspace's rules.
func rule(path string) bool {
	return path == "sandbox" || strings.HasPrefix(path, "sandbox.") || path == "claudeMdExcludes" ||
		path == "permissions.deny" || path == "permissions.disableBypassPermissionsMode"
}

// addAll puts the keys of add into base, whose own place in the settings is path.
func (m *Merged) addAll(base, add map[string]any, path string) {
	for key, value := range add {
		at := strings.TrimPrefix(path+"."+key, ".")
		old, there := base[key]
		if !there {
			base[key] = value
			continue
		}
		switch was := old.(type) {
		case map[string]any:
			if more, ok := value.(map[string]any); ok {
				m.addAll(was, more, at)
				continue
			}
		case []any:
			if more, ok := value.([]any); ok {
				for _, v := range more {
					if !slices.ContainsFunc(was, func(w any) bool { return reflect.DeepEqual(v, w) }) {
						was = append(was, v)
					}
				}
				base[key] = was
				continue
			}
		}
		if reflect.DeepEqual(old, value) {
			continue
		}
		// An object of settings never gives way to another kind of value: rules are in it.
		if _, object := old.(map[string]any); object || rule(at) {
			m.Kept = append(m.Kept, at)
			continue
		}
		base[key] = value
	}
}

// settingsObject reads settings as Claude Code does: one JSON object, maybe after a byte order
// mark, without comments. Numbers keep the form they have.
func settingsObject(data []byte) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))))
	dec.UseNumber()
	var v map[string]any
	if err := dec.Decode(&v); err != nil || v == nil {
		return nil, errNotObject
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errNotObject
	}
	return v, nil
}

func sortedNames(m map[string]any) []string {
	names := make([]string, 0, len(m))
	for name := range m {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
