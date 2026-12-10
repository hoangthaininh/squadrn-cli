package cli

import (
	"slices"
	"testing"
)

func TestLineDiff_ShowsOnlyChangedLines(t *testing.T) {
	tests := []struct {
		name     string
		old, new []string
		want     []string
	}{
		{"same", []string{"a", "b"}, []string{"a", "b"}, nil},
		{"first snapshot", nil, []string{"schema = 1"}, []string{"  + schema = 1"}},
		{"appended", []string{"a"}, []string{"a", "b"}, []string{"  + b"}},
		{"changed", []string{"a", "command = \"x\"", "c"}, []string{"a", "command = \"y\"", "c"},
			[]string{"  - command = \"x\"", "  + command = \"y\""}},
		{"removed", []string{"a", "b", "c"}, []string{"a", "c"}, []string{"  - b"}},
	}
	for _, tt := range tests {
		if got := lineDiff(tt.old, tt.new); !slices.Equal(got, tt.want) {
			t.Errorf("%s: lineDiff = %q, want %q", tt.name, got, tt.want)
		}
	}
}
