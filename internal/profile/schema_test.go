package profile

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"unicode"

	"github.com/hoangthaininh/squadrn-cli/internal/compat"
)

var update = flag.Bool("update", false, "rewrite schema/squadrn.schema.json from the Go types")

// schemaPath is the JSON Schema of squadrn.toml that editors use for completion; make
// schema writes it and this test fails when it drifts from the types.
var schemaPath = filepath.Join("..", "..", "schema", "squadrn.schema.json")

func TestSchema_MatchesTypes(t *testing.T) {
	b, err := json.MarshalIndent(profileSchema(), "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	b = append(b, '\n')
	if *update {
		if err := os.MkdirAll(filepath.Dir(schemaPath), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(schemaPath, b, 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(schemaPath)
	if err != nil {
		t.Fatalf("%v; run make schema", err)
	}
	if !bytes.Equal(b, want) {
		t.Fatalf("%s is out of date with the profile types; run make schema", schemaPath)
	}
}

// Every key the schema names is one the decoder knows: the schema comes from the Go types,
// the keys from their field names, and this ties the two.
func TestSchema_KeysAreDecoderKeys(t *testing.T) {
	src, err := os.ReadFile("validate.go")
	if err != nil {
		t.Fatal(err)
	}
	var walk func(path string, s map[string]any)
	walk = func(path string, s map[string]any) {
		props, _ := s["properties"].(map[string]any)
		for key, sub := range props {
			if !bytes.Contains(src, []byte(`"`+key+`"`)) && !isTier(key) {
				t.Errorf("%s%s is not a key the decoder reads", path, key)
			}
			if m, ok := sub.(map[string]any); ok {
				walk(path+key+".", m)
			}
		}
		if m, ok := s["additionalProperties"].(map[string]any); ok {
			walk(path+"<name>.", m)
		}
	}
	walk("", profileSchema())
}

func isTier(key string) bool {
	for _, t := range tiers {
		if string(t) == key {
			return true
		}
	}
	return false
}

// fieldRules are what the Go types do not say: the values a string may take and the keys a
// table needs, from the same lists the decoder checks against.
var fieldRules = map[string]map[string]any{
	"Defaults.SecretBackend": {"enum": backends},
	"Account.Agent":          {"enum": []Agent{AgentClaude, AgentCodex}},
	"Account.Plan":           {"enum": plans},
	"Account.Auth":           {"enum": auths},
	"Account.Secret":         {"description": "Reference to the API key, such as pass:openai/acme-ci; never the key."},
	"Account.Identity":       {"format": "email"},
	"Workspace.Dir":          {"description": "Absolute path or one that starts with ~/."},
	"Workspace.Claude":       {"pattern": namePattern.String()},
	"Workspace.Codex":        {"pattern": namePattern.String()},
	"Gate.Timeout":           {"pattern": `^[0-9]+(\.[0-9]+)?(ms|s|m)$`},
	"AgentConfig.Toolchains": {"items": map[string]any{"enum": compat.ToolchainNames()}},
	"AgentConfig.Tier":       {"enum": tiers},
	"AgentConfig.Effort":     {"enum": efforts},
}

var requiredKeys = map[string][]string{
	"Account":   {"agent", "auth"},
	"Workspace": {"dir"},
}

// profileSchema is the JSON Schema of squadrn.toml.
func profileSchema() map[string]any {
	tierTable := closed(map[string]any{
		string(TierFast): str(), string(TierBalanced): str(), string(TierDeep): str(),
	})
	s := closed(map[string]any{
		"schema":    map[string]any{"type": "integer", "const": MaxSchema},
		"defaults":  object(reflect.TypeFor[Defaults]()),
		"account":   named(object(reflect.TypeFor[Account]())),
		"workspace": named(object(reflect.TypeFor[Workspace]())),
		"tier": closed(map[string]any{
			"claude": map[string]any{
				"type": "object", "propertyNames": map[string]any{"enum": plans}, "additionalProperties": tierTable,
			},
			"codex": tierTable,
		}),
	})
	s["$schema"] = "https://json-schema.org/draft/2020-12/schema"
	s["$id"] = SchemaURL
	s["title"] = "squadrn profile (squadrn.toml)"
	s["$comment"] = "Generated from internal/profile by make schema; do not edit."
	s["required"] = []string{"schema"}
	return s
}

// object is the schema of a table from a struct: one key per exported field, in snake
// case, except Name, which is the table's own name.
func object(t reflect.Type) map[string]any {
	props := map[string]any{}
	for f := range t.Fields() {
		if !f.IsExported() || f.Name == "Name" {
			continue
		}
		props[snake(f.Name)] = field(t.Name()+"."+f.Name, f.Type)
	}
	s := closed(props)
	if req, ok := requiredKeys[t.Name()]; ok {
		s["required"] = req
	}
	return s
}

func field(name string, t reflect.Type) map[string]any {
	var s map[string]any
	switch t.Kind() {
	case reflect.Bool:
		s = map[string]any{"type": "boolean"}
	case reflect.Slice:
		s = map[string]any{"type": "array", "items": str()}
	case reflect.Struct:
		s = object(t)
	default: // strings, and Duration written as a string
		s = str()
	}
	for k, v := range fieldRules[name] {
		if k == "items" {
			for ik, iv := range v.(map[string]any) {
				s["items"].(map[string]any)[ik] = iv
			}
			continue
		}
		s[k] = v
	}
	return s
}

func str() map[string]any { return map[string]any{"type": "string"} }

func closed(props map[string]any) map[string]any {
	return map[string]any{"type": "object", "properties": props, "additionalProperties": false}
}

// named is a table of tables keyed by account or workspace name.
func named(each map[string]any) map[string]any {
	return map[string]any{
		"type": "object", "propertyNames": map[string]any{"pattern": namePattern.String()}, "additionalProperties": each,
	}
}

// snake turns a Go field name into its TOML key: CodeMode is code_mode.
func snake(name string) string {
	var b strings.Builder
	for i, r := range name {
		if unicode.IsUpper(r) {
			if i > 0 {
				b.WriteByte('_')
			}
			r = unicode.ToLower(r)
		}
		b.WriteRune(r)
	}
	return b.String()
}
