// Command releasenotes writes the top of a release's notes, above the commit list GoReleaser
// adds: a pre-release warning with its install command, the agent versions this release was
// tested with, and the tracked docs sections that changed since the previous release (spec
// "Bảo mật và chuỗi cung ứng"). With -previous it prints that previous tag instead, for
// GORELEASER_PREVIOUS_TAG, so the commit list starts from the same tag; with no previous
// release, the root commit. The maintainer's tool, run by release.yml from the repository
// root; it is not part of the squadrn binary. With -cut it rewrites CHANGELOG.md for the next
// release instead and prints that release's tag, for make release.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"

	"github.com/hoangthaininh/squadrn-cli/internal/compat"
)

const docsTOML = "tools/docscheck/docs.toml"

func main() {
	tagName := flag.String("tag", "", "the release tag, such as v0.1.0-rc.1")
	onlyPrevious := flag.Bool("previous", false, "print the previous tag only")
	doCut := flag.Bool("cut", false, "turn [Unreleased] in CHANGELOG.md into the next release and print its tag")
	version := flag.String("version", "", "with -cut, this tag instead of the computed one, such as v0.3.0-rc.1")
	date := flag.String("date", "", "with -cut, the release date as YYYY-MM-DD")
	flag.Parse()
	var err error
	if *doCut {
		err = runCut(*version, *date)
	} else {
		err = run(*tagName, *onlyPrevious)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "releasenotes:", err)
		os.Exit(1)
	}
}

func run(tagName string, onlyPrevious bool) error {
	tags, err := git("tag", "--list", "v*")
	if err != nil {
		return err
	}
	prev, err := previous(tagName, strings.Fields(tags))
	if err != nil {
		return err
	}
	if onlyPrevious {
		roots, err := git("rev-list", "--max-parents=0", "HEAD")
		if err != nil {
			return err
		}
		start, err := since(prev, strings.Fields(roots))
		if err != nil {
			return err
		}
		fmt.Println(start)
		return nil
	}
	data, err := os.ReadFile(docsTOML)
	if err != nil {
		return err
	}
	now, err := parseDeps(data)
	if err != nil {
		return fmt.Errorf("%s: %w", docsTOML, err)
	}
	n := notes{tag: tagName, prev: prev, agents: testedAgents(), deps: len(now)}
	if prev != "" {
		// A release from before docscheck has no docs.toml: every section is new.
		oldData, _ := git("show", prev+":"+docsTOML)
		old, err := parseDeps([]byte(oldData))
		if err != nil {
			return fmt.Errorf("%s at %s: %w", docsTOML, prev, err)
		}
		n.changes = diffDeps(old, now)
	}
	fmt.Print(n.render())
	return nil
}

// runCut rewrites CHANGELOG.md for the next release, computed from [Unreleased] unless
// version names it, and prints its tag.
func runCut(version, date string) error {
	if !regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`).MatchString(date) {
		return fmt.Errorf("-date %q is not YYYY-MM-DD", date)
	}
	data, err := os.ReadFile("CHANGELOG.md")
	if err != nil {
		return err
	}
	list, err := git("tag", "--list", "v*")
	if err != nil {
		return err
	}
	tags := strings.Fields(list)
	if version == "" {
		body, _, _, err := unreleasedSection(string(data))
		if err != nil {
			return err
		}
		version = nextVersion(body, tags)
	}
	if _, ok := parseTag(version); !ok {
		return fmt.Errorf("%q is not a release tag such as v0.1.0 or v0.1.0-rc.1", version)
	}
	if slices.Contains(tags, version) {
		return fmt.Errorf("tag %s exists already", version)
	}
	prev, err := previous(version, tags)
	if err != nil {
		return err
	}
	out, err := cut(string(data), version, prev, date)
	if err != nil {
		return err
	}
	if err := os.WriteFile("CHANGELOG.md", []byte(out), 0o644); err != nil { //nolint:gosec // a tracked file, world-readable like the rest of the repository
		return err
	}
	fmt.Println(version)
	return nil
}

// since is where the commit list starts: the previous tag, or the root commit when there is
// none. Without it GoReleaser falls back to git describe, which for the first release finds
// its last pre-release and drops every commit before that from the notes.
func since(prev string, roots []string) (string, error) {
	switch {
	case prev != "":
		return prev, nil
	case len(roots) == 1:
		return roots[0], nil
	}
	return "", fmt.Errorf("no previous tag, and the history has %d root commits instead of one", len(roots))
}

// testedAgents is the tested range and ceiling of each agent, from the data the binary
// embeds.
func testedAgents() []agentRange {
	var out []agentRange
	for _, a := range []struct{ id, name string }{{"claude", "Claude Code"}, {"codex", "Codex"}} {
		c, _ := compat.For(a.id)
		out = append(out, agentRange{a.name, c.MinVersion, c.MaxVersion, c.Ceiling})
	}
	return out
}

func git(args ...string) (string, error) {
	var out, stderr bytes.Buffer
	cmd := exec.Command("git", args...) //nolint:gosec // fixed git subcommands; the tag is checked by parseTag first
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return out.String(), nil
}
