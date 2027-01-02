package profile

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/hoangthaininh/squadrn-cli/internal/compat"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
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

// fieldRules are what the Go types do not say: the values a string may take, from the same
// lists the decoder checks against. A plan's values depend on the agent: accountRules.
var fieldRules = map[string]map[string]any{
	"Defaults.SecretBackend": {"enum": backends, "description": "Reserved: accepted so older profiles stay valid; squadrn does not read it."},
	"Account.Agent":          {"enum": Agents()},
	"Account.Plan":           {"description": "Claude: pro, max, ultra, team, enterprise or api. Codex: optional, any value."},
	"Account.Auth":           {"enum": auths},
	"Account.Secret":         {"description": "Reference to the API key or token, such as pass:openai/acme-ci; never the value."},
	"Account.SecretExpires":  {"format": "date", "description": "With auth oauth-token: the day the token ends, so sqd doctor can warn before it."},
	"Account.Identity":       {"format": "email"},
	"Account.OwnSetup":       {"description": "Claude: use your own skills, agents, commands, rules and CLAUDE.md from ~/.claude."},
	"Account.OwnMcp":         {"description": "Claude: use the MCP servers you added for all projects."},
	"Workspace.Dir":          {"description": "Absolute path or one that starts with ~/."},
	"Workspace.Policy":       {"pattern": policyPattern.String()},
	"Workspace.Pick": {"enum": picks, "description": "How the shim picks from the Claude pool when sqd use picked none: " +
		"manual takes the default, least-used the account with the most room by the status line readings."},
	// Go's duration syntax ("1m30s", ".5m") is wider than a pattern can say well.
	"Gate.Timeout":           {"description": `A Go duration such as "90s", above 0 and at most 180s.`},
	"Gate.Sandbox":           {"description": "false runs the command outside a sandbox, for a check that needs the network or Docker. Default: true, on Linux."},
	"AgentConfig.Toolchains": {"items": map[string]any{"enum": compat.ToolchainNames()}},
	"AgentConfig.Tier":       {"enum": tiers},
	"AgentConfig.Effort":     {"enum": efforts},
	"AgentConfig.Safety":     {"enum": safeties},
}

// accountsRule is the schema of a workspace's claude or codex key: one account name, or a
// non-empty list of them whose first is the default (ADR 0039).
func accountsRule() map[string]any {
	name := map[string]any{"type": "string", "pattern": namePattern.String()}
	return map[string]any{
		"type":        []string{"string", "array"},
		"oneOf":       []any{name, map[string]any{"type": "array", "items": name, "minItems": 1, "uniqueItems": true}},
		"description": "An account name, or a list of account names whose first is the default; sqd use picks another one on this machine.",
	}
}

// tableDocs put each table type in a profile, so requiredKeys can ask the decoder which keys
// it needs: the schema cannot drift from the rules.
var tableDocs = map[string]struct{ doc, prefix string }{
	"Defaults":    {"[defaults]", "defaults."},
	"Account":     {"[account.ab]", "account.ab."},
	"Workspace":   {"[workspace.ab]", "workspace.ab."},
	"Gate":        {"[workspace.ab.gate]", "workspace.ab.gate."},
	"AgentConfig": {"[workspace.ab.agent]", "workspace.ab.agent."},
	"tier":        {"[tier.codex]", "tier.codex."},
}

// requiredKeys are the keys the decoder reports as required in an empty table of a type.
func requiredKeys(table string) []string {
	t, ok := tableDocs[table]
	if !ok {
		return nil
	}
	_, err := parse([]byte("schema = 1\n"+t.doc+"\n"), "/home/u", nil)
	var invalid *ValidationError
	if !errors.As(err, &invalid) {
		return nil
	}
	var keys []string
	for _, p := range invalid.Problems {
		key, ok := strings.CutPrefix(p.Path, t.prefix)
		if ok && !strings.Contains(key, ".") && p.Message == msg.Text("profile.problem.required", nil) {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	return keys
}

func TestSchema_RequiredKeysFromTheDecoder(t *testing.T) {
	for table, want := range map[string][]string{
		"Account": {"agent", "auth"}, "Workspace": {"dir"}, "tier": {"balanced", "deep", "fast"},
		"Defaults": nil, "Gate": nil, "AgentConfig": nil,
	} {
		if got := requiredKeys(table); !slices.Equal(got, want) {
			t.Errorf("requiredKeys(%s) = %v, want %v", table, got, want)
		}
	}
}

// accountRules are the account rules that span keys, as if/then pairs: a Claude account
// needs a plan from the list, api-key and oauth-token need a secret and no other auth takes
// one, oauth-token is for Claude, and a Claude account with wif needs plan "api".
func accountRules() []any {
	is := func(values map[string]string) map[string]any {
		props := map[string]any{}
		for k, v := range values {
			props[k] = map[string]any{"const": v}
		}
		return map[string]any{"properties": props, "required": slices.Sorted(maps.Keys(values))}
	}
	claude, token := string(AgentClaude), string(AuthOAuthToken)
	withSecret := map[string]any{"enum": []Auth{AuthAPIKey, AuthOAuthToken}}
	return []any{
		map[string]any{"if": is(map[string]string{"agent": claude}), "then": map[string]any{
			"properties": map[string]any{"plan": map[string]any{"enum": plans}},
		}},
		map[string]any{
			"if":   map[string]any{"properties": map[string]any{"auth": withSecret}, "required": []string{"auth"}},
			"then": map[string]any{"required": []string{"secret"}},
		},
		map[string]any{
			"if": map[string]any{
				"properties": map[string]any{"auth": map[string]any{"not": withSecret}},
				"required":   []string{"auth"},
			},
			"then": map[string]any{"not": map[string]any{"required": []string{"secret"}}},
		},
		map[string]any{"if": is(map[string]string{"agent": claude, "auth": string(AuthWIF)}), "then": map[string]any{
			"required": []string{"plan"}, "properties": map[string]any{"plan": map[string]any{"const": "api"}},
		}},
		map[string]any{"if": is(map[string]string{"auth": token}), "then": map[string]any{
			"properties": map[string]any{
				"agent":  map[string]any{"const": claude},
				"plan":   map[string]any{"not": map[string]any{"const": "api"}},
				"secret": map[string]any{"not": map[string]any{"pattern": "^op://"}},
			},
		}, "else": map[string]any{"not": map[string]any{"required": []string{"secret_expires"}}}},
	}
}

// profileSchema is the JSON Schema of squadrn.toml.
func profileSchema() map[string]any {
	tierTable := closed(map[string]any{
		string(TierFast): str(), string(TierBalanced): str(), string(TierDeep): str(),
	})
	tierTable["required"] = requiredKeys("tier")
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
		if !f.IsExported() || f.Name == "Name" || f.Name == "Pools" {
			continue
		}
		props[snake(f.Name)] = field(t.Name()+"."+f.Name, f.Type)
	}
	if t.Name() == "Workspace" { // Pools: a key for each agent
		for _, a := range Agents() {
			props[string(a)] = accountsRule()
		}
	}
	s := closed(props)
	if req := requiredKeys(t.Name()); len(req) > 0 {
		s["required"] = req
	}
	if t.Name() == "Account" {
		s["allOf"] = accountRules()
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
