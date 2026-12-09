// Command docscheck tells the maintainer when Claude Code or Codex changed a behavior squadrn
// depends on. It compares each section listed in docs.toml with the current official docs,
// reports pages added to or removed from each site's llms.txt, and with -commands compares
// the subcommands of the installed agents with internal/compat/agents.toml. It only reports;
// docs.toml is edited by hand. It is not part of the squadrn binary.
//
//	go run ./tools/docscheck            check every dep and index
//	go run ./tools/docscheck -record    also write sections/ and index/ for the next diff
//	go run ./tools/docscheck -commands  compare claude --help and codex --help with agents.toml
//
// Exit status: 0 nothing changed; otherwise bit 1 something changed and bit 2 something could
// not be checked, so 3 is both.
package main

import (
	"context"
	"flag"
	"io"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr, nil)
	stop()
	os.Exit(code)
}

// run is the whole command; client is nil outside tests, which pass one that reaches a fake
// docs server.
func run(ctx context.Context, args []string, stdout, stderr io.Writer, client *http.Client) int {
	flags := flag.NewFlagSet("docscheck", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dir := flags.String("dir", filepath.Join("tools", "docscheck"), "folder of docs.toml, sections/ and index/")
	record := flags.Bool("record", false, "write the sections and page lists read now into sections/ and index/")
	commands := flags.Bool("commands", false, "compare the Commands of claude --help and codex --help with agents.toml")
	if err := flags.Parse(args); err != nil || flags.NArg() > 0 {
		if err == nil {
			printf(stderr, "docscheck: unexpected argument %q\n", flags.Arg(0))
		}
		return exitUnchecked
	}
	if *commands {
		if *record {
			printf(stderr, "docscheck: -commands records nothing; run -record on its own\n")
			return exitUnchecked
		}
		return checkCommands(ctx, stdout, stderr)
	}
	cat, err := loadCatalog(filepath.Join(*dir, "docs.toml"))
	if err != nil {
		printf(stderr, "docscheck: %v\n", err)
		return exitUnchecked
	}
	if client == nil {
		client = newClient(cat.hosts())
	}
	c := &checker{ctx: ctx, client: client, dir: *dir, cache: map[string]fetched{}}
	var indexes []indexResult
	for _, ix := range cat.Index {
		indexes = append(indexes, c.checkIndex(ix, *record))
	}
	results := make([]result, 0, len(cat.Dep))
	for _, d := range cat.Dep {
		results = append(results, c.checkDep(d))
	}
	code := report(stdout, results, indexes, *record)
	if *record {
		if err := c.record(results, indexes); err != nil {
			printf(stderr, "docscheck: %v\n", err)
			return exitUnchecked
		}
		printf(stdout, "Recorded sections/ and index/. Update the hash and verified date of each changed dep in docs.toml after checking squadrn against it.\n")
	}
	return code
}
