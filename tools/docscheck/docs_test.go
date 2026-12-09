package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadCatalog_Rejects(t *testing.T) {
	const good = `[[index]]
url = "https://code.claude.com/docs/llms.txt"

[[dep]]
id       = "claude.multi-account"
behavior = "b"
url      = "https://code.claude.com/docs/en/authentication.md"
section  = "s"
verified = "2026-12-09"
hash     = "sha256:` + "0000000000000000000000000000000000000000000000000000000000000000" + `"
used_by  = ["shim"]
`
	tests := []struct {
		name, old, new, want string
	}{
		{"unknown key", `used_by  = ["shim"]`, "used_by  = [\"shim\"]\nsection_level = 2", "section_level"},
		{"bad id", `id       = "claude.multi-account"`, `id       = "Claude Multi"`, "id must look like"},
		{"no section", `section  = "s"`, `section  = ""`, "behavior and section are required"},
		{"bad hash", `hash     = "sha256:0`, `hash     = "md5:0`, "hash must be"},
		{"bad date", `verified = "2026-12-09"`, `verified = "yesterday"`, "verified must be a date"},
		{"no users", `used_by  = ["shim"]`, `used_by  = []`, "used_by is empty"},
		{"http page", `url      = "https://code.claude.com/docs/en/authentication.md"`, `url      = "http://code.claude.com/docs/en/authentication.md"`, "plain https URL"},
		{"page with a fragment", `authentication.md"`, `authentication.md#log-in"`, "plain https URL"},
		{"page on another site", `url      = "https://code.claude.com/docs/en/authentication.md"`, `url      = "https://example.com/authentication.md"`, "no [[index]] for example.com"},
		{"two indexes for a site", `[[index]]`, "[[index]]\nurl = \"https://code.claude.com/llms.txt\"\n[[index]]", "a second index"},
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "docs.toml")
	if err := os.WriteFile(path, []byte(good), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadCatalog(path); err != nil {
		t.Fatalf("the good catalog: %v", err)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !strings.Contains(good, tt.old) {
				t.Fatalf("test edits %q, not in the catalog", tt.old)
			}
			if err := os.WriteFile(path, []byte(strings.Replace(good, tt.old, tt.new, 1)), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := loadCatalog(path); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want %q", err, tt.want)
			}
		})
	}
	dup := good + "\n[[dep]]" + strings.SplitN(good, "[[dep]]", 2)[1]
	if err := os.WriteFile(path, []byte(dup), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadCatalog(path); err == nil || !strings.Contains(err.Error(), "duplicate id") {
		t.Errorf("duplicate id: %v", err)
	}
}

// TestRepository_Catalog checks the checked-in docs.toml against what -record wrote next to
// it: every dep has its section text, whose hash is the one docs.toml records, every recorded
// file belongs to a dep or an index, and every index has its page list, listing every dep.
func TestRepository_Catalog(t *testing.T) {
	c, err := loadCatalog("docs.toml")
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Dep) == 0 || len(c.Index) == 0 {
		t.Fatal("docs.toml lists nothing")
	}
	ids := map[string]bool{}
	listed := map[string]bool{}
	for _, host := range c.hosts() {
		data, err := os.ReadFile(filepath.Join("index", host+".txt"))
		if err != nil {
			t.Errorf("index %s: %v", host, err)
			continue
		}
		for _, p := range strings.Split(strings.TrimSpace(string(data)), "\n") {
			listed[p] = true
		}
	}
	for _, d := range c.Dep {
		ids[d.ID] = true
		text, err := os.ReadFile(filepath.Join("sections", d.ID+".md"))
		if err != nil {
			t.Errorf("%s: %v", d.ID, err)
			continue
		}
		if got := hashOf(strings.TrimSuffix(string(text), "\n")); got != d.Hash {
			t.Errorf("%s: sections/%s.md hashes to %s, docs.toml says %s", d.ID, d.ID, got, d.Hash)
		}
		if !listed[d.URL] {
			t.Errorf("%s: %s is not in the recorded llms.txt of its site", d.ID, d.URL)
		}
	}
	files, _ := filepath.Glob(filepath.Join("sections", "*.md"))
	for _, f := range files {
		if id := strings.TrimSuffix(filepath.Base(f), ".md"); !ids[id] {
			t.Errorf("%s belongs to no dep", f)
		}
	}
	indexFiles, _ := filepath.Glob(filepath.Join("index", "*.txt"))
	if len(indexFiles) != len(c.Index) {
		t.Errorf("index/ has %d files for %d indexes", len(indexFiles), len(c.Index))
	}
}

// TestBinaryLeavesDocscheckOut: the release binary does not contain docscheck, and nothing
// under internal/ imports it.
func TestBinaryLeavesDocscheckOut(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go list")
	}
	out, err := exec.Command("go", "list", "-deps", "../../cmd/squadrn", "../../internal/...").CombinedOutput()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, out)
	}
	if strings.Contains(string(out), "tools/docscheck") {
		t.Errorf("docscheck is a dependency of the binary or of internal/:\n%s", out)
	}
	if !strings.Contains(string(out), "squadrn-cli/internal/cli") {
		t.Errorf("go list did not list the binary's packages:\n%s", out)
	}
}
