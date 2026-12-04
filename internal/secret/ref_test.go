package secret

import "testing"

func TestRef_Valid(t *testing.T) {
	for ref, want := range map[Ref]bool{
		"pass:openai/acme-ci": true,
		"keychain:acme":       true,
		"op://vault/item/key": true,
		"env:OPENAI_API_KEY":  true,
		"pass:":               false,
		"pass:   ":            false,
		"op://":               false,
		"sk-live-abc123":      false,
		"":                    false,
		"https://example.com": false,
	} {
		if got := ref.Valid(); got != want {
			t.Errorf("Ref(%q).Valid() = %v, want %v", ref, got, want)
		}
	}
}
