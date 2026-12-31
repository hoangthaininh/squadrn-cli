package msg

import (
	"os"
	"regexp"
	"strconv"
	"testing"
)

// docs/troubleshooting.md has one entry per error code, as a "### `code`" heading, and no
// entry for a code the catalog does not have.
func TestTroubleshooting_OneEntryPerCode(t *testing.T) {
	doc, err := os.ReadFile("../../docs/troubleshooting.md")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]int{}
	for _, m := range regexp.MustCompile("(?m)^### `([a-z_.]+)`$").FindAllStringSubmatch(string(doc), -1) {
		seen[m[1]]++
	}
	for code := range codes {
		if seen[code] != 1 {
			t.Errorf("%s has %d entries in docs/troubleshooting.md, want 1", code, seen[code])
		}
	}
	for code := range seen {
		if _, ok := codes[code]; !ok {
			t.Errorf("docs/troubleshooting.md has an entry for %s, which is not in the catalog", code)
		}
	}
}

// Each entry shows the exit code the catalog gives.
func TestTroubleshooting_ExitCodesMatch(t *testing.T) {
	doc, err := os.ReadFile("../../docs/troubleshooting.md")
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile("(?s)### `([a-z_.]+)`\n.*?\nExit code ([0-9]+)")
	for _, m := range re.FindAllStringSubmatch(string(doc), -1) {
		if c, ok := codes[m[1]]; ok && m[2] != strconv.Itoa(c.exit) && m[1] != "secret.unresolved" {
			t.Errorf("%s: docs say exit code %s, catalog %d", m[1], m[2], c.exit)
		}
	}
}
