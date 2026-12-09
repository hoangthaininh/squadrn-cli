package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"time"
)

const (
	maxPage      = 8 << 20
	fetchTimeout = 30 * time.Second
	userAgent    = "squadrn-docscheck"
)

// errNotFound is a page the site says is gone (404 or 410): the dependency is missing.
var errNotFound = errors.New("page not found")

// newClient fetches over HTTPS from the given hosts only, redirects included.
func newClient(hosts []string) *http.Client {
	return &http.Client{
		Timeout: fetchTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			if req.URL.Scheme != "https" || !slices.Contains(hosts, req.URL.Host) {
				return fmt.Errorf("redirect to %s, outside the docs sites", req.URL.Redacted())
			}
			return nil
		},
	}
}

// fetch gets one page; a 404 or 410 is errNotFound, any other failure an error of its own.
func fetch(ctx context.Context, client *http.Client, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	switch {
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		return nil, errNotFound
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("%s: HTTP %d", url, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxPage+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxPage {
		return nil, fmt.Errorf("%s: larger than %d bytes", url, maxPage)
	}
	return body, nil
}

// indexLink is a Markdown link in an llms.txt.
var indexLink = regexp.MustCompile(`\]\((https://[^)\s]+)\)`)

// pages lists the URLs an llms.txt links to, sorted and without repeats.
func pages(llms []byte) []string {
	var out []string
	for _, m := range indexLink.FindAllSubmatch(llms, -1) {
		out = append(out, string(m[1]))
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// printf writes a report line. A report that cannot be written has no reader left to tell, so
// the error is dropped here, in one place.
func printf(w io.Writer, format string, args ...any) {
	_, _ = fmt.Fprintf(w, format, args...)
}
