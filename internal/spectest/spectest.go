// Package spectest gives tests the text of the spec, docs/spec.md and the files under
// docs/spec, so a test fails when code and spec drift apart.
package spectest

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Dir is the docs folder of the repository.
func Dir() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..", "docs")
}

// Read returns the whole spec, the index first, then each file by name.
func Read(t testing.TB) string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(Dir(), "spec", "*.md"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no spec files: %v", err)
	}
	var b strings.Builder
	for _, path := range append([]string{filepath.Join(Dir(), "spec.md")}, files...) {
		data, err := os.ReadFile(path) //nolint:gosec // a file of the repository
		if err != nil {
			t.Fatal(err)
		}
		b.Write(data)
		b.WriteString("\n")
	}
	return b.String()
}

// Section returns what follows the heading line, such as "### Mã thoát", up to the next heading.
func Section(t testing.TB, heading string) string {
	t.Helper()
	var body strings.Builder
	found, in, fenced := 0, false, false
	for _, line := range strings.Split(Read(t), "\n") {
		if strings.HasPrefix(line, "```") {
			fenced = !fenced
		}
		if !fenced && strings.HasPrefix(line, "#") { // in a code block it is a comment
			if in = line == heading; in {
				found++
			}
			continue
		}
		if in {
			body.WriteString(line + "\n")
		}
	}
	if found != 1 {
		t.Fatalf("the spec has %d headings %q, want 1", found, heading)
	}
	return body.String()
}
