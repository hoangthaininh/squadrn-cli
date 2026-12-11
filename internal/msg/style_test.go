package msg

import (
	"regexp"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

// Style rules from "Đặc tả UX dòng lệnh": ASCII only (so no emoji), no stray spaces, at most
// 100 characters per printed line, an error's first line lowercase without a trailing period,
// a reason that is a full sentence, and a Run: line that is a command. Why lines are exempt
// from the length rule because the printer wraps them to the terminal width.
const maxLine = 100

// statusSymbols are the only non-ASCII runes of the catalog, in kindStatus texts for the
// status line Claude Code draws in its own interface, never pasted into a log (ADR 0039):
// the separator, the mark of a window at or above usage_warn, and the reset time.
var statusSymbols = strings.NewReplacer("\u00b7", ".", "\u26a0", "!", "\u21bb", "@", "\u2192", ">")

var placeholder = regexp.MustCompile(`\{([^{}]*)\}`)

func TestCatalog_StyleRules(t *testing.T) {
	for c, e := range codes {
		for _, what := range e.what.forms() {
			checkCommon(t, c+" what", what, len("error: "))
			checkDetail(t, c+" what", what)
		}
		checkCommon(t, c+" why", e.why, -1)
		checkSentence(t, c+" why", e.why)
		checkCommon(t, c+" run", e.run+e.note, len("  Run: "))
		checkRun(t, c, e.run, e.note)
	}
	for k, tx := range texts {
		for _, p := range tx.parts {
			for _, s := range p.forms() {
				for _, line := range strings.Split(s, "\n") {
					if tx.kind == kindStatus {
						line = statusSymbols.Replace(line)
					}
					checkCommonLine(t, k, line, len("  "), tx.kind == kindExamples)
				}
				switch tx.kind {
				case kindSentence:
					checkSentence(t, k, s)
				case kindPrompt:
					checkStartUpper(t, k, s)
					if !strings.HasSuffix(s, "?") && !strings.HasSuffix(s, ":") {
						t.Errorf("%s: a prompt ends with ? or : (%q)", k, s)
					}
				case kindLabel:
					checkStartUpper(t, k, s)
					if strings.HasSuffix(s, ".") {
						t.Errorf("%s: a label has no trailing period (%q)", k, s)
					}
				case kindDetail, kindStatus:
					checkDetail(t, k, s)
				case kindValue:
					if strings.Contains(s, " ") {
						t.Errorf("%s: a value is one token without spaces (%q)", k, s)
					}
				case kindCommand:
					checkRun(t, k, s, "")
				case kindExamples:
					for _, line := range strings.Split(s, "\n") {
						if !strings.HasPrefix(line, "sqd ") && !strings.HasPrefix(line, "squadrn ") {
							t.Errorf("%s: each example starts with the command (%q)", k, line)
						}
					}
				default:
					t.Errorf("%s: unknown kind %d", k, tx.kind)
				}
			}
		}
	}
}

func checkCommon(t *testing.T, where, s string, prefix int) {
	t.Helper()
	checkCommonLine(t, where, s, prefix, false)
}

func checkCommonLine(t *testing.T, where, s string, prefix int, aligned bool) {
	t.Helper()
	for _, r := range s {
		if r < 0x20 || r > 0x7e {
			t.Errorf("%s: non-printable or non-ASCII rune %q in %q", where, r, s)
		}
	}
	if s != strings.TrimSpace(s) || s == "" {
		t.Errorf("%s: empty or padded with spaces (%q)", where, s)
	}
	if !aligned && strings.Contains(s, "  ") {
		t.Errorf("%s: double space in %q", where, s)
	}
	if prefix >= 0 && prefix+len(s) > maxLine {
		t.Errorf("%s: %d characters with its prefix, over %d (%q)", where, prefix+len(s), maxLine, s)
	}
	for _, m := range placeholder.FindAllStringSubmatch(s, -1) {
		if !regexp.MustCompile(`^[a-z][a-z_]*$`).MatchString(m[1]) {
			t.Errorf("%s: bad placeholder {%s}", where, m[1])
		}
	}
	if strings.Count(s, "{") != strings.Count(s, "}") {
		t.Errorf("%s: unbalanced braces in %q", where, s)
	}
}

// checkDetail: lowercase start (or a placeholder or quote), no trailing period.
func checkDetail(t *testing.T, where, s string) {
	t.Helper()
	first, _ := utf8.DecodeRuneInString(s)
	if unicode.IsUpper(first) {
		t.Errorf("%s: starts with an uppercase letter (%q)", where, s)
	}
	if strings.HasSuffix(s, ".") {
		t.Errorf("%s: ends with a period (%q)", where, s)
	}
}

func checkSentence(t *testing.T, where, s string) {
	t.Helper()
	checkStartUpper(t, where, s)
	if !strings.HasSuffix(s, ".") && !strings.HasSuffix(s, "?") {
		t.Errorf("%s: a sentence ends with a period (%q)", where, s)
	}
}

// checkStartUpper allows a placeholder or the product name, which is always lowercase.
func checkStartUpper(t *testing.T, where, s string) {
	t.Helper()
	if s[0] == '{' || strings.HasPrefix(s, "squadrn ") {
		return
	}
	if !unicode.IsUpper(rune(s[0])) {
		t.Errorf("%s: starts with a lowercase letter (%q)", where, s)
	}
}

// checkRun: a bare command (lowercase first word, no trailing period) that runs as it is, or,
// when no command fixes the problem, an explanation sentence.
func checkRun(t *testing.T, where, run, note string) {
	t.Helper()
	if run == "" {
		checkSentence(t, where+" explanation", note)
		return
	}
	if unicode.IsUpper(rune(run[0])) || strings.HasSuffix(run, ".") || strings.HasSuffix(run, ",") {
		t.Errorf("%s: a command starts lowercase and has no trailing punctuation (%q)", where, run)
	}
	if note != "" {
		t.Errorf("%s: a Run: line is a bare command; put the prose in the reason (%q)", where, note)
	}
}
