package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Result statuses: same, changed and missing as the spec names them, and error when the
// page could not be read at all, which says nothing about the docs.
const (
	statusSame    = "same"
	statusChanged = "changed"
	statusMissing = "missing"
	statusError   = "error"
)

// result is the outcome for one dep.
type result struct {
	dep     dep
	status  string
	reason  string // why missing or error
	hash    string // the section's hash now, when found
	text    string // the normalized section now, when found
	diff    []string
	hasRec  bool // sections/<id>.md exists, and diff is against it
	recDiff bool // that text matches docs.toml's hash
}

// indexResult compares one site's llms.txt with the page list recorded for it.
type indexResult struct {
	host        string
	pages       []string // now; nil when the index could not be read
	added, gone []string
	err         error
}

// checker holds what one run fetched, so a page used by several deps is read once.
type checker struct {
	ctx    context.Context
	client *http.Client
	dir    string // the folder of docs.toml, sections/ and index/
	cache  map[string]fetched
}

type fetched struct {
	body []byte
	err  error
}

func (c *checker) get(u string) ([]byte, error) {
	if f, ok := c.cache[u]; ok {
		return f.body, f.err
	}
	body, err := fetch(c.ctx, c.client, u)
	c.cache[u] = fetched{body, err}
	return body, err
}

// checkIndex reads one llms.txt and compares its links with index/<host>.txt. When recording,
// a missing list is the first one.
func (c *checker) checkIndex(ix index, recording bool) indexResult {
	u, _ := url.Parse(ix.URL)
	r := indexResult{host: u.Host}
	body, err := c.get(ix.URL)
	if err != nil {
		r.err = err
		return r
	}
	r.pages = pages(body)
	if len(r.pages) == 0 {
		r.err = fmt.Errorf("%s lists no pages", ix.URL)
		return r
	}
	recorded, err := os.ReadFile(c.indexFile(r.host))
	switch {
	case errors.Is(err, fs.ErrNotExist) && recording:
		return r
	case errors.Is(err, fs.ErrNotExist):
		r.err = fmt.Errorf("no recorded page list for %s; run with -record", r.host)
		return r
	case err != nil:
		r.err = err
		return r
	}
	before := splitLines(strings.TrimSuffix(string(recorded), "\n"))
	slices.Sort(before) // a hand edit or a merge may have broken the order
	for _, p := range r.pages {
		if _, found := slices.BinarySearch(before, p); !found {
			r.added = append(r.added, p)
		}
	}
	for _, p := range before {
		if _, found := slices.BinarySearch(r.pages, p); !found {
			r.gone = append(r.gone, p)
		}
	}
	return r
}

// checkDep cuts the dep's section out of its page and compares its hash with docs.toml.
func (c *checker) checkDep(d dep) result {
	r := result{dep: d}
	body, err := c.get(d.URL)
	switch {
	case errors.Is(err, errNotFound):
		r.status, r.reason = statusMissing, "the page is gone"
		return r
	case err != nil:
		r.status, r.reason = statusError, err.Error()
		return r
	}
	section, err := cut(body, d.Section)
	if err != nil {
		r.status, r.reason = statusMissing, fmt.Sprintf("section %q: %v", d.Section, err)
		return r
	}
	r.text = normalize(section)
	r.hash = hashOf(r.text)
	if r.hash == d.Hash {
		r.status = statusSame
		return r
	}
	r.status = statusChanged
	if old, err := os.ReadFile(c.sectionFile(d.ID)); err == nil {
		recorded := strings.TrimSuffix(string(old), "\n")
		r.hasRec, r.diff, r.recDiff = true, lineDiff(recorded, r.text), hashOf(recorded) == d.Hash
	}
	return r
}

func (c *checker) sectionFile(id string) string { return filepath.Join(c.dir, "sections", id+".md") }
func (c *checker) indexFile(host string) string { return filepath.Join(c.dir, "index", host+".txt") }

// record writes the section texts and page lists read in this run, for the next run's diffs
// and new-page report. docs.toml is never written: the maintainer reviews each change and
// updates its hash and verified date by hand.
func (c *checker) record(results []result, indexes []indexResult) error {
	for _, dir := range []string{"sections", "index"} {
		if err := os.MkdirAll(filepath.Join(c.dir, dir), 0o750); err != nil {
			return err
		}
	}
	for _, r := range results {
		if r.status == statusSame || r.status == statusChanged {
			if err := os.WriteFile(c.sectionFile(r.dep.ID), []byte(r.text+"\n"), 0o600); err != nil {
				return err
			}
		}
	}
	for _, ix := range indexes {
		if ix.pages != nil {
			if err := os.WriteFile(c.indexFile(ix.host), []byte(strings.Join(ix.pages, "\n")+"\n"), 0o600); err != nil {
				return err
			}
		}
	}
	return nil
}

// Exit status bits: a run can both find a change and fail to check something, and the change
// must still reach the maintainer.
const (
	exitChanged   = 1
	exitUnchecked = 2
)

// report prints every result and returns the exit status: exitChanged when a dep changed or
// went missing or an index gained or lost pages, plus exitUnchecked when something could not
// be checked.
func report(w io.Writer, results []result, indexes []indexResult, recorded bool) int {
	listed, read := map[string]bool{}, map[string]bool{}
	for _, ix := range indexes {
		if ix.pages != nil {
			read[ix.host] = true
		}
		for _, p := range ix.pages {
			listed[p] = true
		}
	}
	status := 0
	worse := func(s int) { status |= s }
	count := map[string]int{}
	for _, ix := range indexes {
		if ix.err != nil {
			printf(w, "error    index %s: %v\n", ix.host, ix.err)
			worse(exitUnchecked)
			continue
		}
		for _, p := range ix.added {
			printf(w, "new page %s\n", p)
		}
		for _, p := range ix.gone {
			printf(w, "gone page %s\n", p)
		}
		if !recorded && len(ix.added)+len(ix.gone) > 0 {
			worse(exitChanged)
		}
	}
	for _, r := range results {
		count[r.status]++
		d := r.dep
		switch r.status {
		case statusSame:
			printf(w, "same     %s\n", d.ID)
		case statusChanged:
			printf(w, "changed  %s  %s  %q  (used by %s)\n", d.ID, d.URL, d.Section, strings.Join(d.UsedBy, ", "))
			printf(w, "         behavior: %s\n", d.Behavior)
			printf(w, "         hash now: %s\n", r.hash)
			printDiff(w, r)
			worse(exitChanged)
		case statusMissing:
			printf(w, "missing  %s  %s: %s  (used by %s)\n", d.ID, d.URL, r.reason, strings.Join(d.UsedBy, ", "))
			worse(exitChanged)
		case statusError:
			printf(w, "error    %s: %s\n", d.ID, r.reason)
			worse(exitUnchecked)
		}
		if u, _ := url.Parse(d.URL); r.status != statusError && read[u.Host] && !listed[d.URL] {
			printf(w, "         %s is not in its site's llms.txt\n", d.URL)
			worse(exitChanged)
		}
	}
	printf(w, "\n%d same, %d changed, %d missing, %d errors\n",
		count[statusSame], count[statusChanged], count[statusMissing], count[statusError])
	return status
}

func printDiff(w io.Writer, r result) {
	switch {
	case !r.hasRec:
		printf(w, "         no recorded text for a diff; the section now:\n")
		for _, line := range indentLines(splitLines(r.text)) {
			printf(w, "%s\n", line)
		}
		return
	case len(r.diff) == 0:
		printf(w, "         sections/%s.md already holds this text; docs.toml's hash is older\n", r.dep.ID)
		return
	case !r.recDiff:
		printf(w, "         diff against sections/%s.md, which does not match docs.toml's hash:\n", r.dep.ID)
	default:
		printf(w, "         diff:\n")
	}
	lines := r.diff
	if len(lines) > maxDiffLines {
		lines = append(lines[:maxDiffLines:maxDiffLines], fmt.Sprintf("... %d more lines", len(r.diff)-maxDiffLines))
	}
	for _, line := range indentLines(lines) {
		printf(w, "%s\n", line)
	}
}

func indentLines(lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = "         " + l
	}
	return out
}
