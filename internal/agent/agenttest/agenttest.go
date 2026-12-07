// Package agenttest gives adapter tests the spec's sample profile and its config samples,
// read from docs/spec.md, so a test fails when code and spec drift apart.
package agenttest

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/hoangthaininh/squadrn-cli/internal/profile"
)

// Home and Binary are the paths the spec's samples use.
const (
	Home   = "/home/you"
	Binary = "/home/you/.local/bin/squadrn"
)

// Spec returns docs/spec.md.
func Spec(t *testing.T) string {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	data, err := os.ReadFile(filepath.Join(filepath.Dir(file), "..", "..", "..", "docs", "spec.md"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// Block returns the body of the spec's fenced block of language lang whose body starts
// with first; it fails the test when there is none or more than one.
func Block(t *testing.T, lang, first string) string {
	t.Helper()
	open := "```" + lang + "\n" + first
	spec := Spec(t)
	if n := strings.Count(spec, open); n != 1 {
		t.Fatalf("spec has %d %s blocks starting with %q, want 1", n, lang, first)
	}
	body := spec[strings.Index(spec, open)+len("```"+lang+"\n"):]
	end := strings.Index(body, "\n```")
	if end < 0 {
		t.Fatalf("the %s block starting with %q is not closed", lang, first)
	}
	return body[:end+1]
}

// Profile loads the spec's sample profile with Home as the home directory.
func Profile(t *testing.T) *profile.Profile {
	t.Helper()
	path := filepath.Join(t.TempDir(), "squadrn.toml")
	if err := os.WriteFile(path, []byte(Block(t, "toml", "schema = 1\n\n[defaults]")), 0o600); err != nil {
		t.Fatal(err)
	}
	p, err := profile.Load(path, Home)
	if err != nil {
		t.Fatal(err)
	}
	return p
}
