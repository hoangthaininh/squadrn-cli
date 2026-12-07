package secret

import "testing"

func TestRefValid_AcceptsOnlyReferences(t *testing.T) {
	tests := []struct {
		ref  Ref
		want bool
	}{
		{"pass:openai/acme-ci", true},
		{"pass:acme", true},
		{"keychain:squadrn/acme", true},
		{"keychain:squadrn/openai/acme", true}, // the account part may hold a slash
		{"keychain:OpenAI API Key/me", true},   // keychain services often hold spaces
		{"pass:work/open ai", true},
		{"op://vault/item/field", true},
		{"op://Dev/OpenAI CI/credential", true}, // 1Password names may hold spaces
		{"op://vault/item/section/field", true},
		{"env:OPENAI_API_KEY", true},
		{"env:_KEY1", true},

		{"pass:", false},
		{"op://", false},
		{"env:", false},
		{"keychain:", false},
		{"", false},
		{"sk-ant-api03-abcdef", false},
		{"PASS:x", false},
		{"pass: x", false},
		{"pass:x\n", false},
		{"pass:-c", false},        // would be read as a flag of pass
		{"pass:/abs/path", false}, // pass paths are relative to the store
		{"pass:a//b", false},
		{"pass:../outside", false},
		{"pass:a/./b", false},
		{"keychain:squadrn", false},
		{"keychain:/acme", false},
		{"keychain:squadrn/", false},
		{"keychain:squadrn/ me", false},
		{"keychain:squadrn/a\tb", false},
		{"pass:a /b", false},
		{"op://vault/item", false},
		{"op://vault//field", false},
		{"op://v/i/s/f/extra", false},
		{"op://vault/item/ field", false},
		{"op://vault/item/field\t", false},
		{"env:A B", false},
		{"env:1KEY", false},
		{"env:KEY-NAME", false},
		{"env:KEY=x", false},
	}
	for _, tt := range tests {
		if got := tt.ref.Valid(); got != tt.want {
			t.Errorf("Ref(%q).Valid() = %v, want %v", tt.ref, got, tt.want)
		}
	}
}

func TestRefBackend(t *testing.T) {
	for ref, want := range map[Ref]string{
		"pass:a":            BackendPass,
		"keychain:s/a":      BackendKeychain,
		"op://v/i/f":        BackendOnePassword,
		"env:K":             BackendEnv,
		"sk-ant-api03-abcd": "",
		"":                  "",
	} {
		if got := ref.Backend(); got != want {
			t.Errorf("Ref(%q).Backend() = %q, want %q", ref, got, want)
		}
	}
}

func FuzzRefValid(f *testing.F) {
	for _, s := range []string{"pass:a/b", "keychain:s/a", "op://v/i/f", "env:K", "pass:-x", "op://a b/c/d", "env:\x00"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		r := Ref(s)
		if !r.Valid() {
			return
		}
		if r.Backend() == "" {
			t.Fatalf("valid %q has no backend", s)
		}
		if _, err := r.command(); err != nil && r.Backend() != BackendEnv {
			t.Fatalf("valid %q has no command: %v", s, err)
		}
	})
}
