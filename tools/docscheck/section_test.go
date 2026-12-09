package main

import (
	"errors"
	"strings"
	"testing"
)

const page = `> ## Documentation Index
> Fetch the complete documentation index at: https://code.claude.com/docs/llms.txt

# Authentication

> Log in to Claude Code.

## Log in to Claude Code

Run claude.

### Log in with multiple accounts

Set CLAUDE_CONFIG_DIR.

` + "```toml" + `
# cli_auth_credentials_store = "file"
## not a heading either
` + "```" + `

#### Deeper

Still inside.

## Set up team authentication

Other text.

## Duplicate

one

## Duplicate

two
`

func TestCut(t *testing.T) {
	got, err := cut([]byte(page), "Log in with multiple accounts")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"### Log in with multiple accounts", "Set CLAUDE_CONFIG_DIR.", "# cli_auth_credentials_store", "## not a heading either", "#### Deeper", "Still inside."} {
		if !strings.Contains(got, want) {
			t.Errorf("section has no %q:\n%s", want, got)
		}
	}
	// It ends at the next heading of the same or a higher level.
	if strings.Contains(got, "Set up team authentication") {
		t.Errorf("section runs past its end:\n%s", got)
	}
	whole, err := cut([]byte(page), "Log in to Claude Code")
	if err != nil || !strings.Contains(whole, "Still inside.") || strings.Contains(whole, "Other text.") {
		t.Errorf("parent section = %q, %v", whole, err)
	}
	last, err := cut([]byte(page), "Set up team authentication")
	if err != nil || !strings.Contains(last, "Other text.") || strings.Contains(last, "Duplicate") {
		t.Errorf("section before a sibling = %q, %v", last, err)
	}
}

func TestCut_Missing(t *testing.T) {
	for _, tt := range []struct {
		heading string
		want    error
	}{
		{"Log in with several accounts", errNoSection},
		{"not a heading either", errNoSection},  // inside a code block
		{"Documentation Index", errNoSection},   // inside a blockquote
		{"log in to claude code", errNoSection}, // case matters
		{"Duplicate", errManySections},
	} {
		if _, err := cut([]byte(page), tt.heading); !errors.Is(err, tt.want) {
			t.Errorf("cut(%q) = %v, want %v", tt.heading, err, tt.want)
		}
	}
}

func TestCut_HeadingForms(t *testing.T) {
	doc := "## Closed heading ##\nbody\n  ## Indented heading\nmore\n####### Seven\n#Nospace\n"
	if got, err := cut([]byte(doc), "Closed heading"); err != nil || !strings.Contains(got, "body") {
		t.Errorf("closed heading = %q, %v", got, err)
	}
	if _, err := cut([]byte(doc), "Indented heading"); err != nil {
		t.Errorf("heading indented by up to three spaces: %v", err)
	}
	for _, h := range []string{"Seven", "Nospace"} {
		if _, err := cut([]byte(doc), h); !errors.Is(err, errNoSection) {
			t.Errorf("%q is not a heading: %v", h, err)
		}
	}
	tilde := "~~~\n## Inside tilde fence\n~~~\n## After\n"
	if _, err := cut([]byte(tilde), "Inside tilde fence"); !errors.Is(err, errNoSection) {
		t.Errorf("heading in a ~~~ fence: %v", err)
	}
	// A fence closes only with the same character, at least as long.
	long := "````\n```\n## Still code\n````\n## Out\n"
	if _, err := cut([]byte(long), "Still code"); !errors.Is(err, errNoSection) {
		t.Errorf("heading inside a four-backtick fence: %v", err)
	}
}

func TestNormalize_IgnoresWhitespaceOnly(t *testing.T) {
	a := "## Title\r\n\r\n  Some   text\there.  \n\n\n- item\n"
	b := "## Title\nSome text here.\n- item"
	if normalize(a) != normalize(b) || hashOf(normalize(a)) != hashOf(normalize(b)) {
		t.Errorf("normalize(%q) = %q, normalize(%q) = %q", a, normalize(a), b, normalize(b))
	}
	if normalize("Some text") == normalize("Some test") {
		t.Error("a changed word normalizes the same")
	}
	if got := hashOf("x"); !strings.HasPrefix(got, "sha256:") || len(got) != len("sha256:")+64 {
		t.Errorf("hashOf = %q", got)
	}
}

func TestCut_DeeplyIndentedFence(t *testing.T) {
	doc := "## Steps\n1. Run:\n\n    ```bash\n# Notes\n    ```\n\n## Next\n"
	got, err := cut([]byte(doc), "Steps")
	if err != nil || !strings.Contains(got, "# Notes") {
		t.Errorf("cut = %q, %v", got, err)
	}
}
