// Command releasenotes writes the top of a release's notes, above the commit list GoReleaser
// adds: a pre-release warning with its install command, the agent versions this release was
// tested with, and the tracked docs sections that changed since the previous release (spec
// "Bảo mật và chuỗi cung ứng"). With -previous it prints that previous tag instead, for
// GORELEASER_PREVIOUS_TAG, so the commit list starts from the same tag; with no previous
// release, the root commit. The maintainer's tool, run by release.yml from the repository
// root; it is not part of the squadrn binary.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/hoangthaininh/squadrn-cli/internal/compat"
)

const docsTOML = "tools/docscheck/docs.toml"

func main() {
	tagName := flag.String("tag", "", "the release tag, such as v0.1.0-rc.1")
	onlyPrevious := flag.Bool("previous", false, "print the previous tag only")
	flag.Parse()
	if err := run(*tagName, *onlyPrevious); err != nil {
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
