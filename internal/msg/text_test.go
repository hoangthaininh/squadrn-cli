package msg

import (
	"maps"
	"slices"
	"testing"
)

// The keys of "Chuỗi thông điệp thường" in docs/spec.md; the catalog may hold more.
var specTexts = []string{
	"plan.header", "plan.summary", "plan.confirm", "apply.done", "apply.nothing", "apply.dry_run",
	"apply.recovered", "cancelled", "hint.next", "hint.run", "doctor.summary", "doctor.clean",
	"init.path_confirm", "init.new_shell", "login.done", "purge.confirm", "profile.confirm",
	"profile.current", "version.line", "version.update",
}

func TestCatalog_HoldsEverySpecText(t *testing.T) {
	keys := slices.Sorted(maps.Keys(texts))
	for _, k := range specTexts {
		if _, ok := slices.BinarySearch(keys, k); !ok {
			t.Errorf("text %q from the spec is missing", k)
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
