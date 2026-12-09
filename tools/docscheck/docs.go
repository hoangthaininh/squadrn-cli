package main

import (
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"

	"github.com/pelletier/go-toml/v2"
)

// catalog is docs.toml: the docs indexes to watch and every behavior squadrn depends on.
type catalog struct {
	Index []index `toml:"index"`
	Dep   []dep   `toml:"dep"`
}

// index is one site's llms.txt; its page list is recorded in index/<host>.txt.
type index struct {
	URL string `toml:"url"`
}

// dep is one behavior: the section of a docs page that states it, and the hash of that
// section when it was last read and checked against squadrn.
type dep struct {
	ID       string   `toml:"id"`
	Behavior string   `toml:"behavior"`
	URL      string   `toml:"url"`
	Section  string   `toml:"section"`
	Verified string   `toml:"verified"`
	Hash     string   `toml:"hash"`
	UsedBy   []string `toml:"used_by"`
}

var (
	depID    = regexp.MustCompile(`^[a-z]+(\.[a-z0-9-]+)+$`)
	hashForm = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
)

// loadCatalog reads and checks docs.toml: unknown keys, a duplicate id, a page on a host with
// no index, or a field missing or malformed is an error, so a typo cannot hide a dependency.
func loadCatalog(path string) (catalog, error) {
	data, err := os.ReadFile(path) //nolint:gosec // the maintainer's own docs.toml
	if err != nil {
		return catalog{}, err
	}
	var c catalog
	dec := toml.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		var strict *toml.StrictMissingError
		if errors.As(err, &strict) {
			return catalog{}, fmt.Errorf("%s: unknown key:\n%s", filepath.Base(path), strict.String())
		}
		return catalog{}, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	hosts := map[string]bool{}
	for _, ix := range c.Index {
		u, err := httpsURL(ix.URL)
		if err != nil {
			return catalog{}, fmt.Errorf("index %q: %w", ix.URL, err)
		}
		if hosts[u.Host] {
			return catalog{}, fmt.Errorf("index %q: a second index for %s", ix.URL, u.Host)
		}
		hosts[u.Host] = true
	}
	seen := map[string]bool{}
	for i, d := range c.Dep {
		where := fmt.Sprintf("dep %d (%s)", i+1, d.ID)
		switch {
		case !depID.MatchString(d.ID):
			return catalog{}, fmt.Errorf("%s: id must look like claude.plugin-dirs-env", where)
		case seen[d.ID]:
			return catalog{}, fmt.Errorf("%s: duplicate id", where)
		case d.Behavior == "" || d.Section == "":
			return catalog{}, fmt.Errorf("%s: behavior and section are required", where)
		case !hashForm.MatchString(d.Hash):
			return catalog{}, fmt.Errorf("%s: hash must be sha256:<64 hex digits>", where)
		case len(d.UsedBy) == 0:
			return catalog{}, fmt.Errorf("%s: used_by is empty", where)
		}
		if _, err := time.Parse(time.DateOnly, d.Verified); err != nil {
			return catalog{}, fmt.Errorf("%s: verified must be a date such as 2026-12-09", where)
		}
		u, err := httpsURL(d.URL)
		if err != nil {
			return catalog{}, fmt.Errorf("%s: %w", where, err)
		}
		if !hosts[u.Host] {
			return catalog{}, fmt.Errorf("%s: no [[index]] for %s", where, u.Host)
		}
		seen[d.ID] = true
	}
	return c, nil
}

// hosts are the only hosts docscheck fetches from: those of the indexes.
func (c catalog) hosts() []string {
	var out []string
	for _, ix := range c.Index {
		u, _ := url.Parse(ix.URL)
		out = append(out, u.Host)
	}
	slices.Sort(out)
	return out
}

func httpsURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Fragment != "" {
		return nil, fmt.Errorf("url %q must be a plain https URL", raw)
	}
	return u, nil
}
