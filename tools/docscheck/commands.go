package main

import (
	"context"
	"io"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/compat"
)

// helpTimeout bounds "<agent> --help", which opens no session and needs no sign-in.
const helpTimeout = 30 * time.Second

// watchedAgents are the agents whose subcommands agents.toml lists.
var watchedAgents = []string{"claude", "codex"}

// checkCommands compares the Commands section of each agent's --help, from the binary on
// PATH, with the subcommands agents.toml sorts into session and non_session: the shim relies
// on that list to tell a subcommand from a prompt. A subcommand only in the help is new and
// fails the check. One only in the list is printed but passes, since agents hide commands
// from --help (claude daemon) and the help alone cannot tell hidden from removed. Flags in
// the list are not subcommands and are skipped.
func checkCommands(ctx context.Context, stdout, stderr io.Writer) int {
	status := 0
	for _, name := range watchedAgents {
		a, ok := compat.For(name)
		if !ok {
			printf(stderr, "docscheck: %s is not in internal/compat/agents.toml\n", name)
			status |= exitUnchecked
			continue
		}
		path, err := exec.LookPath(name)
		if err != nil {
			printf(stderr, "docscheck: %s is not installed: %v\n", name, err)
			status |= exitUnchecked
			continue
		}
		hctx, cancel := context.WithTimeout(ctx, helpTimeout)
		out, err := exec.CommandContext(hctx, path, "--help").Output() //nolint:gosec // the agent found on PATH, a fixed argument
		cancel()
		if err != nil {
			printf(stderr, "docscheck: %s --help: %v\n", name, err)
			status |= exitUnchecked
			continue
		}
		help := agent.ParseCommands(out)
		if len(help) == 0 {
			printf(stderr, "docscheck: %s --help has no Commands section\n", name)
			status |= exitUnchecked
			continue
		}
		var known []string
		for _, c := range slices.Concat(a.Session, a.NonSession) {
			if !strings.HasPrefix(c, "-") {
				known = append(known, c)
			}
		}
		added, gone := 0, 0
		for _, c := range help {
			if !slices.Contains(known, c) {
				printf(stdout, "new command   %s %s\n", name, c)
				added++
			}
		}
		for _, c := range known {
			if !slices.Contains(help, c) {
				printf(stdout, "not in help   %s %s (hidden or removed; check by hand)\n", name, c)
				gone++
			}
		}
		printf(stdout, "%s: %d subcommands in --help, %d new, %d not in help\n", name, len(help), added, gone)
		if added > 0 {
			status |= exitChanged
		}
	}
	return status
}
