package msg

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestCatalog_MatchesSpecTexts reads the table "Chuỗi thông điệp thường" of docs/spec.md and
// checks that every key is in the catalog with exactly that string. Each placeholder is
// filled with its own name, so a plural renders its plural form and no part is dropped.
func TestCatalog_MatchesSpecTexts(t *testing.T) {
	spec, err := os.ReadFile(filepath.Join("..", "..", "docs", "spec.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, table, ok := strings.Cut(string(spec), "\n### Chuỗi thông điệp thường\n")
	if !ok {
		t.Fatal("docs/spec.md has no section \"Chuỗi thông điệp thường\"")
	}
	table, _, _ = strings.Cut(table, "\n\n#")
	row := regexp.MustCompile("(?m)^\\| `([a-z_.]+)` \\| `([^`]+)` \\|")
	placeholder := regexp.MustCompile(`\{([a-z_]+)\}`)
	rows := row.FindAllStringSubmatch(table, -1)
	if len(rows) < 20 {
		t.Fatalf("found %d rows in the spec table, want at least 20", len(rows))
	}
	for _, r := range rows {
		key, want := r[1], r[2]
		if _, ok := texts[key]; !ok {
			t.Errorf("text %q from the spec is missing", key)
			continue
		}
		args := map[string]string{}
		for _, m := range placeholder.FindAllStringSubmatch(want, -1) {
			args[m[1]] = "{" + m[1] + "}"
		}
		if got := Text(key, args); got != want {
			t.Errorf("Text(%q) = %q, spec says %q", key, got, want)
		}
	}
}

func TestText_Formats(t *testing.T) {
	tests := []struct {
		key  string
		args map[string]string
		want string
	}{
		{"version.line", map[string]string{"version": "1.2.3", "commit": "abc", "date": "2026-12-04"}, "squadrn 1.2.3 (abc, built 2026-12-04)"},
		{"apply.done", map[string]string{"count": "1"}, "Applied 1 change."},
		{"apply.done", map[string]string{"count": "2"}, "Applied 2 changes."},
		{"apply.done", map[string]string{"count": "0"}, "Applied 0 changes."},
		{"plan.summary", map[string]string{"create": "1", "modify": "1", "delete": "0"}, "1 to create, 1 to modify"},
		{"plan.summary", map[string]string{"create": "0", "modify": "0", "delete": "3"}, "3 to delete"},
		{"doctor.summary", map[string]string{"fail": "1", "warn": "1"}, "1 failure, 1 warning"},
		{"doctor.summary", map[string]string{"fail": "2", "warn": "0"}, "2 failures, 0 warnings"},
		{"profile.confirm", map[string]string{"count": "1", "remote": "origin"}, "Apply 1 new profile commit from origin?"},
		{"apply.recovered", map[string]string{"count": "1"}, "Finished 1 change left by an interrupted run."},
		{"usage.unknown_command", map[string]string{"name": "x"}, `unknown command "x"`},
	}
	for _, tt := range tests {
		if got := Text(tt.key, tt.args); got != tt.want {
			t.Errorf("Text(%q, %v) = %q, want %q", tt.key, tt.args, got, tt.want)
		}
	}
}

func TestText_UnknownKeyIsVisible(t *testing.T) {
	if got := Text("no.such_key", nil); got != "no.such_key" {
		t.Fatalf("Text(unknown) = %q, want the key itself", got)
	}
}

// The doctor's shim line agrees with the number of agents it names.
func TestText_ShimOKAgreesWithCount(t *testing.T) {
	for count, want := range map[string]string{
		"1": "claude resolves to ~/s",
		"2": "claude and codex resolve to ~/s",
	} {
		agents := "claude"
		if count == "2" {
			agents = "claude and codex"
		}
		if got := Text("doctor.shim.ok", map[string]string{"agents": agents, "count": count, "dir": "~/s"}); got != want {
			t.Errorf("count %s: %q, want %q", count, got, want)
		}
	}
}
