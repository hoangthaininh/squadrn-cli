package spectest

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Code, ADRs and docs cite a section of the spec by its name, so the index must say which file
// holds each one, in order, and a name must mean one section.
func TestIndex_ListsEverySection(t *testing.T) {
	index, err := os.ReadFile(filepath.Join(Dir(), "spec.md"))
	if err != nil {
		t.Fatal(err)
	}
	rows := map[string]string{}
	for _, m := range regexp.MustCompile("(?m)^\\| \\[`(spec/[a-z-]+\\.md)`\\]\\((spec/[a-z-]+\\.md)\\) \\| [^|]+ \\| (.+) \\|$").FindAllStringSubmatch(string(index), -1) {
		if m[1] != m[2] {
			t.Errorf("%s links to %s", m[1], m[2])
		}
		rows[m[1]] = m[3]
	}
	files, _ := filepath.Glob(filepath.Join(Dir(), "spec", "*.md"))
	seen := map[string]string{}
	for _, path := range files {
		name := "spec/" + filepath.Base(path)
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var sections []string
		var subs []string
		flush := func() {
			if len(sections) > 0 && len(subs) > 0 {
				sections[len(sections)-1] += ": " + strings.Join(subs, "; ")
			}
			subs = nil
		}
		fenced := false
		for _, line := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(line, "```") {
				fenced = !fenced
			}
			level, title, _ := strings.Cut(line, " ")
			if fenced || level != "##" && level != "###" {
				continue
			}
			// A file may be one part of a section, headed ### as it was in it.
			if level == "##" || len(sections) == 0 || strings.HasPrefix(sections[0], "§") {
				flush()
				mark := ""
				if level == "###" {
					mark = "§"
				}
				if other := seen[title]; other != "" {
					t.Errorf("%q is in %s and %s", title, other, name)
				}
				seen[title] = name
				sections = append(sections, mark+"**"+title+"**")
				continue
			}
			subs = append(subs, title)
		}
		flush()
		want := strings.ReplaceAll(strings.Join(sections, "<br>"), "§", "")
		if got, ok := rows[name]; !ok || got != want {
			t.Errorf("the row of %s in docs/spec.md:\n%s\nwant:\n%s", name, got, want)
		}
		delete(rows, name)
	}
	for name := range rows {
		t.Errorf("docs/spec.md lists %s, which is not there", name)
	}
}

func TestSection(t *testing.T) {
	if s := Section(t, "### Mã thoát"); !strings.Contains(s, "| ") {
		t.Errorf("Section = %q", s)
	}
}
