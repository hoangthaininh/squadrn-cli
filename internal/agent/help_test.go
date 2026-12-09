package agent

import (
	"reflect"
	"testing"
)

func TestParseCommands_TakesNamesAtTheCommandColumn(t *testing.T) {
	help := "Usage: claude [options] [command] [prompt]\n\nOptions:\n  -h, --help   Show help\n\n" +
		"Commands:\n" +
		"  agents [options]        List configured agents\n" +
		"  plugin|plugins          Manage plugins; this description wraps\n" +
		"                          onto the next line\n" +
		"  update|upgrade          Check for updates\n" +
		"  Weird                   not a command name\n" +
		"\nExamples:\n  claude agents\n"

	got := ParseCommands([]byte(help))

	want := []string{"agents", "plugin", "plugins", "update", "upgrade"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseCommands() = %v, want %v", got, want)
	}
	if got := ParseCommands([]byte("no commands here\n")); got == nil || len(got) != 0 {
		t.Fatalf("ParseCommands() without a section = %#v, want an empty list", got)
	}
}
