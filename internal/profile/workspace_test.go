package profile

import (
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func loadSample(t *testing.T, home string) *Profile {
	t.Helper()
	p, err := Load(filepath.Join("testdata", "sample.toml"), home)
	if err != nil {
		t.Fatalf("Load(sample.toml) = %v, problems %+v", err, problemsOrNil(err))
	}
	return p
}

// INV-2: the longest prefix wins, at directory boundaries.
func TestWorkspaceFor_LongestPrefixAtDirectoryBoundaries(t *testing.T) {
	home := t.TempDir()
	p := loadSample(t, home)
	tests := []struct {
		dir, want string
	}{
		{filepath.Join(home, "work", "acme"), "acme"},
		{filepath.Join(home, "work", "acme", "api", "src"), "acme"},
		{filepath.Join(home, "work", "acme-old"), "acme-old"},
		{filepath.Join(home, "work", "acme-old", "x"), "acme-old"},
		{filepath.Join(home, "work", "acmeold"), ""},
		{filepath.Join(home, "work"), ""},
		{filepath.Join(home, "code"), "personal"},
		{filepath.Join(home, "code", "globex"), "personal"},
		{home, ""},
	}
	for _, tt := range tests {
		ws, ok := p.WorkspaceFor(tt.dir)
		if ok != (tt.want != "") || ws.Name != tt.want {
			t.Errorf("WorkspaceFor(%q) = %q, %v; want %q", tt.dir, ws.Name, ok, tt.want)
		}
	}
}

func TestWorkspaceFor_NestedMostSpecificWins(t *testing.T) {
	home := t.TempDir()
	p, err := Load(writeProfile(t, with("[workspace.api]\ndir = \"~/work/acme/api\"")), home)
	if err != nil {
		t.Fatal(err)
	}
	if ws, _ := p.WorkspaceFor(filepath.Join(home, "work", "acme", "api", "cmd")); ws.Name != "api" {
		t.Errorf("WorkspaceFor(nested) = %q, want api", ws.Name)
	}
	if ws, _ := p.WorkspaceFor(filepath.Join(home, "work", "acme", "web")); ws.Name != "acme" {
		t.Errorf("WorkspaceFor(sibling) = %q, want acme", ws.Name)
	}
}

func TestWorkspaceFor_IgnoresCaseOnMacOS(t *testing.T) {
	home := t.TempDir()
	p := loadSample(t, home)
	ws, ok := p.WorkspaceFor(filepath.Join(home, "WORK", "Acme", "api"))
	if runtime.GOOS == "darwin" {
		if !ok || ws.Name != "acme" {
			t.Fatalf("WorkspaceFor(other case) = %q, %v; want acme on macOS", ws.Name, ok)
		}
		return
	}
	if ok {
		t.Fatalf("WorkspaceFor(other case) = %q; paths are case-sensitive on %s", ws.Name, runtime.GOOS)
	}
}

func TestWorkspaceFor_ResolvesSymlinks(t *testing.T) {
	home := t.TempDir()
	realDir := filepath.Join(home, "work", "acme")
	if err := os.MkdirAll(filepath.Join(realDir, "api"), 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(home, "shortcut")
	if err := os.Symlink(realDir, link); err != nil {
		t.Fatal(err)
	}
	p := loadSample(t, home)
	if ws, ok := p.WorkspaceFor(filepath.Join(link, "api")); !ok || ws.Name != "acme" {
		t.Errorf("WorkspaceFor(through a link) = %q, %v; want acme", ws.Name, ok)
	}

	// The workspace directory itself may be the link.
	p2, err := Load(writeProfile(t, strings.Replace(base, `"~/work/acme"`, `"~/shortcut"`, 1)), home)
	if err != nil {
		t.Fatal(err)
	}
	if ws, ok := p2.WorkspaceFor(filepath.Join(realDir, "api")); !ok || ws.Name != "acme" {
		t.Errorf("WorkspaceFor(real path, linked workspace) = %q, %v; want acme", ws.Name, ok)
	}
}

func TestWorkspaceFor_ProfileNotBuiltByLoad(t *testing.T) {
	home := t.TempDir()
	p := &Profile{Workspaces: map[string]Workspace{
		"b": {Dir: filepath.Join(home, "x")},
		"a": {Dir: filepath.Join(home, "x")},
		"c": {Dir: filepath.Join(home, "x", "y")},
	}}
	if ws, ok := p.WorkspaceFor(filepath.Join(home, "x", "z")); !ok || ws.Name != "a" {
		t.Errorf("WorkspaceFor(tie) = %q, %v; want a, the first name", ws.Name, ok)
	}
	if ws, ok := p.WorkspaceFor(filepath.Join(home, "x", "y")); !ok || ws.Name != "c" {
		t.Errorf("WorkspaceFor(nested) = %q, %v; want c", ws.Name, ok)
	}
}

var inv2Seed = flag.Uint64("inv2.seed", 0, "seed for TestWorkspaceFor_INV2Property; 0 picks one")

// INV-2 property: with random nesting and the tables in random order, every directory
// resolves to the workspace whose directory is its longest prefix, as a plain oracle that
// compares path components says. Reproduce a failure with -inv2.seed=<seed>.
func TestWorkspaceFor_INV2Property(t *testing.T) {
	seed := *inv2Seed
	if seed == 0 {
		seed = uint64(time.Now().UnixNano())
	}
	t.Logf("INV-2 seed %d (rerun with -inv2.seed=%d)", seed, seed)
	rng := rand.New(rand.NewPCG(seed, seed)) //nolint:gosec // a seeded generator makes failures reproducible
	segments := []string{"a", "a-old", "ab", "b", "a.b", "c"}

	for round := 0; round < 50; round++ {
		home := t.TempDir()
		var dirs []string // relative to home, unique
		seen := map[string]bool{}
		for len(dirs) < 2+rng.IntN(6) {
			depth := 1 + rng.IntN(4)
			parts := make([]string, depth)
			for i := range parts {
				parts[i] = segments[rng.IntN(len(segments))]
			}
			rel := filepath.Join(parts...)
			if seen[rel] {
				continue
			}
			seen[rel] = true
			dirs = append(dirs, rel)
			// Half the directories exist, so resolved and unresolved paths meet; on macOS
			// the temp dir itself sits behind the /var symlink.
			if rng.IntN(2) == 0 {
				if err := os.MkdirAll(filepath.Join(home, rel), 0o700); err != nil {
					t.Fatal(err)
				}
			}
		}
		order := rng.Perm(len(dirs))
		var doc strings.Builder
		doc.WriteString("schema = 1\n")
		for _, i := range order {
			fmt.Fprintf(&doc, "\n[workspace.w%d]\ndir = \"~/%s\"\n", i, filepath.ToSlash(dirs[i]))
		}
		p, err := Load(writeProfile(t, doc.String()), home)
		if err != nil {
			t.Fatalf("seed %d round %d: Load() = %v, problems %+v", seed, round, err, problemsOrNil(err))
		}
		for q := 0; q < 20; q++ {
			parts := make([]string, 1+rng.IntN(5))
			for i := range parts {
				parts[i] = segments[rng.IntN(len(segments))]
			}
			query := filepath.Join(parts...)
			want := oracle(dirs, query)
			ws, ok := p.WorkspaceFor(filepath.Join(home, query))
			got := ""
			if ok {
				got = ws.Name
			}
			if got != want {
				t.Fatalf("seed %d round %d: WorkspaceFor(~/%s) = %q, want %q; workspaces %v", seed, round, query, got, want, dirs)
			}
		}
	}
}

// oracle picks the workspace whose directory has the most leading components in common
// with query and is wholly its prefix.
func oracle(dirs []string, query string) string {
	q := strings.Split(query, string(filepath.Separator))
	best, bestLen := "", 0
	for i, d := range dirs {
		parts := strings.Split(d, string(filepath.Separator))
		if len(parts) > len(q) || len(parts) <= bestLen {
			continue
		}
		match := true
		for j := range parts {
			if parts[j] != q[j] {
				match = false
				break
			}
		}
		if match {
			best, bestLen = fmt.Sprintf("w%d", i), len(parts)
		}
	}
	return best
}
