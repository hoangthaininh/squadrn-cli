package profile

import (
	"errors"
	"os"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

func TestPlanAccountKeys(t *testing.T) {
	const rest = "[account.bb]\nagent = \"claude\"\nauth = \"subscription\"\n"
	set := []Key{{"auth", "oauth-token"}, {"secret", "pass:claude/a"}, {"secret_expires", "2027-12-31"}}
	for _, tt := range []struct {
		name, in, want string // want empty: refused
		keys           []Key
	}{
		{"keeps spaces, comments and order",
			"# top\n[account.aa] # mine\nagent = \"claude\"\nauth  = \"subscription\" # by hand\n\n# next\n" + rest,
			"# top\n[account.aa] # mine\nagent = \"claude\"\nauth  = \"oauth-token\" # by hand\nsecret = \"pass:claude/a\"\nsecret_expires = \"2027-12-31\"\n\n# next\n" + rest, set},
		{"lines up with the key above",
			"[account.aa]\n  auth      = 'subscription'\n  agent     = \"claude\"\n" + rest,
			"[account.aa]\n  auth      = \"oauth-token\"\n  agent     = \"claude\"\n  secret    = \"pass:claude/a\"\n  secret_expires = \"2027-12-31\"\n" + rest, set},
		{"at the end without a newline",
			rest + "[account.aa]\nagent = \"claude\"\nauth = \"subscription\"",
			rest + "[account.aa]\nagent = \"claude\"\nauth = \"oauth-token\"\nsecret = \"pass:claude/a\"\nsecret_expires = \"2027-12-31\"", set},
		{"with Windows line endings",
			"[account.aa]\r\nagent = \"claude\"\r\nauth = \"subscription\"\r\n",
			"[account.aa]\r\nagent = \"claude\"\r\nauth = \"oauth-token\"\r\nsecret = \"pass:claude/a\"\r\nsecret_expires = \"2027-12-31\"\r\n", set},
		{"takes a key out",
			"[account.aa]\nagent = \"claude\"\nauth = \"oauth-token\"\nsecret = \"env:A\"\nsecret_expires = \"2026-01-01\" # old\nown_mcp = true\n" + rest,
			"[account.aa]\nagent = \"claude\"\nauth = \"oauth-token\"\nsecret = \"pass:claude/a\"\nown_mcp = true\n" + rest,
			[]Key{{"auth", "oauth-token"}, {"secret", "pass:claude/a"}, {"secret_expires", ""}}},
		{"an inline table", "account.aa = {agent = \"claude\", auth = \"subscription\"}\n" + rest, "", set},
		{"dotted keys", "[account]\naa.agent = \"claude\"\naa.auth = \"subscription\"\n" + rest, "", set},
	} {
		t.Run(tt.name, func(t *testing.T) {
			doc := "schema = 1\n" + tt.in
			path := writeProfile(t, doc)
			home := t.TempDir()
			plan, err := PlanAccountKeys(path, "aa", tt.keys, func(p *Profile) {
				a := p.Accounts["aa"]
				a.Auth, a.Secret, a.SecretExpires = AuthOAuthToken, "pass:claude/a", tt.keys[2].Value
				p.Accounts["aa"] = a
			}, func(k string) string { return map[string]string{"HOME": home}[k] })
			if tt.want == "" {
				var e *msg.Error
				if !errors.As(err, &e) || e.Code != "profile.not_editable" {
					t.Fatalf("err = %v, want profile.not_editable", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := plan.Write(); err != nil {
				t.Fatal(err)
			}
			if got, _ := os.ReadFile(path); string(got) != "schema = 1\n"+tt.want {
				t.Errorf("profile =\n%s\nwant\nschema = 1\n%s", got, tt.want)
			}
		})
	}
}
