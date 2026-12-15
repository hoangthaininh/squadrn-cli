package doctor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The gateway key in managed-settings.json or a drop-in file gives one info line; null, a
// hidden or non-JSON file, broken JSON or the key nested elsewhere give none (ADR 0050).
func TestGatewaySignIn_ReadsTheManagedFiles(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		want  bool
	}{
		{"none", nil, false},
		{"main file", map[string]string{"managed-settings.json": `{"inferenceIdpOidc": {"clientId": "secret-ish", "issuer": "https://idp.example"}}`}, true},
		{"drop-in", map[string]string{"managed-settings.json": `{}`, "managed-settings.d/20-gateway.json": `{"inferenceIdpOidc": {}}`}, true},
		{"null", map[string]string{"managed-settings.json": `{"inferenceIdpOidc": null}`}, false},
		{"hidden drop-in", map[string]string{"managed-settings.d/.20-gateway.json": `{"inferenceIdpOidc": {}}`}, false},
		{"not json", map[string]string{"managed-settings.d/gateway.txt": `{"inferenceIdpOidc": {}}`}, false},
		{"broken", map[string]string{"managed-settings.json": `{"inferenceIdpOidc": {},}`}, false},
		{"nested", map[string]string{"managed-settings.json": `{"env": {"inferenceIdpOidc": "x"}}`}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, body := range tt.files {
				path := filepath.Join(dir, name)
				if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			r := &runner{d: Deps{ManagedDir: dir}}
			got := r.gatewaySignIn("machine")
			if (len(got) == 1) != tt.want {
				t.Fatalf("checks = %+v, want a line: %v", got, tt.want)
			}
			if tt.want && (got[0].Level != LevelInfo || got[0].Problem != nil || !strings.Contains(got[0].Message, "LLM gateway") || strings.Contains(got[0].Message, "idp.example")) {
				t.Errorf("check = %+v", got[0])
			}
		})
	}
}

func TestManagedDir_PerSystem(t *testing.T) {
	for goos, want := range map[string]string{"darwin": "/Library/Application Support/ClaudeCode", "linux": "/etc/claude-code", "windows": `C:\Program Files\ClaudeCode`, "plan9": ""} {
		if got := managedDir(goos); got != want {
			t.Errorf("managedDir(%s) = %q, want %q", goos, got, want)
		}
	}
}
