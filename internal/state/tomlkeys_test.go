package state

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

const codexConfig = `# Managed by squadrn. Regenerate with: sqd sync
model           = "gpt-old"   # tier.codex.balanced
sandbox_mode    = "workspace-write"

# Credentials stay in auth.json under this CODEX_HOME, one login per account.
cli_auth_credentials_store = "file"

[sandbox_workspace_write]
network_access = false

# mine
[projects."/x"]
trust_level = "trusted"   # by hand
notes = """
[agents]
model = "not a key"
"""

[hooks.state."/x:stop:0:0"]
trusted_hash = "sha256:1"
`

func TestTOMLDoc_EditsOnlyItsLine(t *testing.T) {
	for _, tt := range []struct {
		name, in string
		edit     func(*tomlDoc)
		old, new string // the one difference; old "" means new is the whole result
	}{
		{"replace, comment kept", codexConfig, func(d *tomlDoc) { d.put("model", []byte(`"gpt-new"`)) }, `"gpt-old"`, `"gpt-new"`},
		{"replace a boolean", codexConfig, func(d *tomlDoc) { d.put("sandbox_workspace_write.network_access", []byte("true")) }, "network_access = false", "network_access = true"},
		{"add above the first key", codexConfig, func(d *tomlDoc) { d.put("effort", []byte(`"low"`)) }, "model           =", "effort = \"low\"\nmodel           ="},
		{"add to a table", codexConfig, func(d *tomlDoc) { d.put("sandbox_workspace_write.more", []byte("1")) }, "[sandbox_workspace_write]\n", "[sandbox_workspace_write]\nmore = 1\n"},
		{"add a table", codexConfig, func(d *tomlDoc) { d.put("agents.fast", []byte(`"x"`)) }, "\"sha256:1\"\n", "\"sha256:1\"\n\n[agents]\nfast = \"x\"\n"},
		{"drop a line", codexConfig, func(d *tomlDoc) { d.drop("model") }, "model           = \"gpt-old\"   # tier.codex.balanced\n", ""},
		{"drop the last key of a table", codexConfig, func(d *tomlDoc) { d.drop("sandbox_workspace_write.network_access") }, "[sandbox_workspace_write]\nnetwork_access = false\n\n", ""},
		{"an empty file", "", func(d *tomlDoc) { d.put("a", []byte("1")); d.put("b.c", []byte("true")) }, "", "a = 1\n\n[b]\nc = true\n"},
		{"no newline at the end", "[b]", func(d *tomlDoc) { d.put("b.c", []byte("true")) }, "", "[b]\nc = true\n"},
		{"a first key over two lines", "a = [\n  1,\n]\n", func(d *tomlDoc) { d.put("b", []byte("2")) }, "", "b = 2\na = [\n  1,\n]\n"},
		{"escaped quotes and CRLF", "m = \"a\\\"b\" # x\r\nn = 1\r\n", func(d *tomlDoc) { d.put("m", []byte(`"c"`)) }, "\"a\\\"b\"", `"c"`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			want := tt.new
			if tt.old != "" {
				if strings.Count(tt.in, tt.old) != 1 {
					t.Fatalf("%q is not once in the sample", tt.old)
				}
				want = strings.Replace(tt.in, tt.old, tt.new, 1)
			}
			d, err := parseTOML([]byte(tt.in))
			if err != nil {
				t.Fatal(err)
			}
			tt.edit(d)
			if !d.ok() || string(d.encode()) != want {
				t.Errorf("ok %v, left:\n%s\nwant:\n%s", d.ok(), d.encode(), want)
			}
		})
	}
}

// A form squadrn does not write is left alone rather than edited by guess.
func TestTOMLDoc_RefusesOtherForms(t *testing.T) {
	for name, tt := range map[string]struct {
		in   string
		edit func(*tomlDoc)
	}{
		"inline table":     {"agents = {fast = \"x\"}\n", func(d *tomlDoc) { d.put("agents.fast", []byte(`"y"`)) }},
		"into an inline":   {"agents = {fast = \"x\"}\n", func(d *tomlDoc) { d.put("agents.slow", []byte(`"y"`)) }},
		"multi-line value": {"m = \"\"\"\nx\"\"\"\n", func(d *tomlDoc) { d.put("m", []byte(`"y"`)) }},
		"drop an array":    {"m = [\n1]\n", func(d *tomlDoc) { d.drop("m") }},
		"dotted table":     {"agents.fast = \"x\"\n", func(d *tomlDoc) { d.put("agents.slow", []byte(`"y"`)) }},
	} {
		d, err := parseTOML([]byte(tt.in))
		if err != nil {
			t.Fatal(name, err)
		}
		if tt.edit(d); d.ok() || string(d.encode()) != tt.in {
			t.Errorf("%s: ok %v, text %q", name, d.ok(), d.encode())
		}
	}
}

// Whatever the document, an edit either fails or changes one value and no other.
func FuzzTOMLDoc(f *testing.F) {
	f.Add([]byte(codexConfig), "model")
	f.Add([]byte("a.b = 1\n[c]\nd = '''\n[e]'''\n"), "c.d")
	f.Fuzz(func(t *testing.T, data []byte, key string) {
		if key != "model" && key != "agents.fast" && key != "c.d" {
			key = "agents.fast"
		}
		d, err := parseTOML(data)
		if err != nil || bytes.Contains(data, []byte("nan")) {
			t.Skip()
		}
		before := cloneTables(d.values)
		d.put(key, []byte(`"v"`))
		if !d.ok() {
			return
		}
		var got map[string]any
		if err := toml.Unmarshal(d.encode(), &got); err != nil {
			t.Fatalf("not TOML any more: %v\n%s", err, d.encode())
		}
		if v, _, _ := jsonDoc(got).lookup(key); v != "v" {
			t.Fatalf("%s = %v", key, v)
		}
		d.drop(key)
		if d.ok() {
			jsonDoc(before).remove(key)
			if !reflect.DeepEqual(withoutEmpty(d.values), withoutEmpty(before)) {
				t.Fatalf("another value changed:\n%s", d.encode())
			}
		}
	})
}
