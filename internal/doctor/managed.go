package doctor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

// gatewayKey is the managed setting that has users sign in to their organization's LLM
// gateway with a company account. That sign-in replaces every credential source from
// ANTHROPIC_AUTH_TOKEN to the subscription login (Claude Code docs, Authentication,
// "Authentication precedence"; LLM gateway rollout, "Set up sign-in with company accounts").
const gatewayKey = "inferenceIdpOidc"

// managedDir is the system folder of Claude Code's managed settings files on goos, "" where
// there is none (Claude Code docs, Managed settings, "Where each mechanism stores the policy").
func managedDir(goos string) string {
	switch goos {
	case "darwin":
		return "/Library/Application Support/ClaudeCode"
	case "linux":
		return "/etc/claude-code"
	case "windows":
		return `C:\Program Files\ClaudeCode`
	}
	return ""
}

// gatewaySignIn notes, as info, that the managed settings files turn on sign-in to the
// company's LLM gateway: every account then goes through it, and squadrn cannot keep them
// apart (ADR 0050). It reads managed-settings.json and the *.json files of
// managed-settings.d, and looks only at whether the key is there, never at its value. An MDM
// policy or server-managed settings, which squadrn does not read, may hold it instead.
func (r *runner) gatewaySignIn(scope string) []Check {
	dir := r.d.ManagedDir
	if dir == "" {
		dir = managedDir(r.d.GOOS)
	}
	if dir == "" {
		return nil
	}
	files := []string{filepath.Join(dir, "managed-settings.json")}
	if entries, err := os.ReadDir(filepath.Join(dir, "managed-settings.d")); err == nil {
		for _, e := range entries {
			if name := e.Name(); !strings.HasPrefix(name, ".") && filepath.Ext(name) == ".json" {
				files = append(files, filepath.Join(dir, "managed-settings.d", name))
			}
		}
	}
	if !slices.ContainsFunc(files, hasGatewayKey) {
		return nil
	}
	return []Check{line(scope, LevelInfo, "claude", msg.Text("doctor.gateway_sign_in", nil))}
}

// hasGatewayKey reports whether the JSON object in path sets the gateway key to something
// other than null. Each value is left undecoded.
func hasGatewayKey(path string) bool {
	b, err := os.ReadFile(path) //nolint:gosec // a fixed system path or a file of its folder
	if err != nil {
		return false
	}
	var top map[string]json.RawMessage
	if json.Unmarshal(b, &top) != nil {
		return false
	}
	v, ok := top[gatewayKey]
	return ok && string(v) != "null"
}
