package shim

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/workspace"
)

// INV-1: from any directory, the agent gets the folder of the account of the workspace that
// owns it, and outside every workspace no variable of an account is set.
func TestShim_INV1_ConfigDirMatchesWorkspaceAccount(t *testing.T) {
	f := newFixture(t)
	seed := rand.Uint64() //nolint:gosec // a logged seed makes failures reproducible
	t.Logf("seed %d", seed)
	r := rand.New(rand.NewPCG(seed, 0)) //nolint:gosec // seeded, so failures reproduce
	parts := []string{"work", "acme", "acme-old", "api", "code", "app", "x", "elsewhere"}
	for range 200 {
		var segs []string
		for range 1 + r.IntN(4) {
			segs = append(segs, parts[r.IntN(len(parts))])
		}
		dir := filepath.Join(segs...)
		pr, call := f.process("claude", dir)
		mustRun(t, pr)

		m, err := workspace.Load(f.dirs, f.home, f.getenv, "1.0.0")
		if err != nil {
			t.Fatal(err)
		}
		ws, inside := m.Resolve(filepath.Join(f.home, dir))
		got, set := call.env["CLAUDE_CONFIG_DIR"]
		switch {
		case !inside && set:
			t.Fatalf("%s is in no workspace but CLAUDE_CONFIG_DIR = %q", dir, got)
		case inside && got != agent.AccountDir(f.dirs, accountNamed(ws.Default(profile.AgentClaude))):
			t.Fatalf("%s (workspace %s): CLAUDE_CONFIG_DIR = %q", dir, ws.Name, got)
		}
	}
}

// INV-9: no package the shim runs links the network stack. The CI job also runs the
// scripts in an empty network namespace on Linux.
func TestShim_INV9_NoNetworkImports(t *testing.T) {
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go toolchain not in PATH")
	}
	out, err := exec.CommandContext(t.Context(), goBin, "list", "-deps", "-json=ImportPath", ".").Output()
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(strings.NewReader(string(out)))
	var deps []string
	for dec.More() {
		var p struct{ ImportPath string }
		if err := dec.Decode(&p); err != nil {
			t.Fatal(err)
		}
		deps = append(deps, p.ImportPath)
	}
	for _, banned := range []string{"net", "net/http", "crypto/tls"} {
		if slices.Contains(deps, banned) {
			t.Errorf("the shim depends on %s", banned)
		}
	}
	if len(deps) < 10 {
		t.Fatalf("go list returned %d packages: %s", len(deps), fmt.Sprint(deps))
	}
}
