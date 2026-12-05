package secret

import "testing"

func TestRefValid_AcceptsOnlyReferences(t *testing.T) {
	tests := []struct {
		ref  Ref
		want bool
	}{
		{"pass:openai/acme-ci", true},
		{"keychain:squadrn/acme", true},
		{"op://vault/item/field", true},
		{"env:OPENAI_API_KEY", true},
		{"pass:", false},
		{"op://", false},
		{"env:", false},
		{"keychain:", false},
		{"", false},
		{"sk-ant-api03-abcdef", false},
		{"PASS:x", false},
		{"pass: x", false},
		{"pass:x\n", false},
		{"env:A B", false},
	}
	for _, tt := range tests {
		if got := tt.ref.Valid(); got != tt.want {
			t.Errorf("Ref(%q).Valid() = %v, want %v", tt.ref, got, tt.want)
		}
	}
}
