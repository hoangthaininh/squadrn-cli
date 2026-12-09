package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// The fake docs site serves an llms.txt and pages at the real paths; the client sends every
// request for a docs host to it, so run fetches exactly the URLs docs.toml names.

const (
	host      = "code.claude.com"
	indexURL  = "https://" + host + "/docs/llms.txt"
	pluginURL = "https://" + host + "/docs/en/plugins.md"
	authURL   = "https://" + host + "/docs/en/authentication.md"
)

const pluginPage = `> ## Documentation Index
> Fetch the complete documentation index at: https://code.claude.com/docs/llms.txt

# Create plugins

## Load plugins from an environment variable

Set CLAUDE_CODE_PLUGIN_DIRS to a folder of plugins.

### Precedence

The variable loads plugins for the session.

## Share plugins

Use a marketplace.
`

const authPage = `# Authentication

## Log in with multiple accounts

Set CLAUDE_CONFIG_DIR per account.
`

type site struct {
	mu    sync.Mutex
	files map[string]string // by path
	codes map[string]int    // a status to answer instead
	moved map[string]string // a path redirected to this absolute URL
}

func newSite() *site {
	return &site{
		files: map[string]string{
			"/docs/llms.txt":             "# Claude Code Docs\n\n## Build\n\n- [Plugins](" + pluginURL + "): create plugins\n- [Authentication](" + authURL + "): log in\n",
			"/docs/en/plugins.md":        pluginPage,
			"/docs/en/authentication.md": authPage,
		},
		codes: map[string]int{},
		moved: map[string]string{},
	}
}

func (s *site) set(path, body string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.files[path] = body
}

func (s *site) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if to, ok := s.moved[r.URL.Path]; ok {
		http.Redirect(w, r, to, http.StatusMovedPermanently)
		return
	}
	if code, ok := s.codes[r.URL.Path]; ok {
		w.WriteHeader(code)
		return
	}
	body, ok := s.files[r.URL.Path]
	if !ok {
		http.NotFound(w, r)
		return
	}
	_, _ = w.Write([]byte(body))
}

// toServer sends a request for any URL to the fake site, keeping its path.
type toServer struct {
	srv *httptest.Server
}

func (t toServer) RoundTrip(req *http.Request) (*http.Response, error) {
	u, _ := url.Parse(t.srv.URL)
	out := req.Clone(req.Context())
	out.URL.Scheme, out.URL.Host = u.Scheme, u.Host
	return t.srv.Client().Transport.RoundTrip(out)
}

// fixture is a docscheck folder whose docs.toml matches the fake site as it starts.
type fixture struct {
	t    *testing.T
	dir  string
	site *site
	srv  *httptest.Server
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{t: t, dir: t.TempDir(), site: newSite()}
	f.srv = httptest.NewUnstartedServer(f.site)
	f.srv.Config.ErrorLog = log.New(io.Discard, "", 0) // a closed connection at the end is no news
	f.srv.StartTLS()
	t.Cleanup(f.srv.Close)
	f.writeCatalog(map[string]string{
		"claude.plugin-dirs-env": hashOfSection(t, pluginPage, "Load plugins from an environment variable"),
		"claude.multi-account":   hashOfSection(t, authPage, "Log in with multiple accounts"),
	}, nil)
	// The recorded state of the last run: every section and the page list.
	if code, out := f.run("-record"); code != 0 {
		t.Fatalf("record: exit %d\n%s", code, out)
	}
	return f
}

func hashOfSection(t *testing.T, page, title string) string {
	t.Helper()
	s, err := cut([]byte(page), title)
	if err != nil {
		t.Fatal(err)
	}
	return hashOf(normalize(s))
}

func (f *fixture) writeCatalog(hashes map[string]string, edit func(string) string) {
	f.t.Helper()
	toml := fmt.Sprintf(`# docs.toml of a test
[[index]]
url = %q

[[dep]]
id       = "claude.plugin-dirs-env"
behavior = "CLAUDE_CODE_PLUGIN_DIRS loads plugins for the session"
url      = %q
section  = "Load plugins from an environment variable"
verified = "2026-12-09"
hash     = %q
used_by  = ["sync", "env"]

[[dep]]
id       = "claude.multi-account"
behavior = "One config folder per account"
url      = %q
section  = "Log in with multiple accounts"
verified = "2026-12-09"
hash     = %q
used_by  = ["shim"]
`, indexURL, pluginURL, hashes["claude.plugin-dirs-env"], authURL, hashes["claude.multi-account"])
	if edit != nil {
		toml = edit(toml)
	}
	if err := os.WriteFile(filepath.Join(f.dir, "docs.toml"), []byte(toml), 0o600); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) run(args ...string) (int, string) {
	f.t.Helper()
	client := newClient([]string{host})
	client.Transport = toServer{f.srv}
	var out, errOut bytes.Buffer
	code := run(context.Background(), append([]string{"-dir", f.dir}, args...), &out, &errOut, client)
	return code, out.String() + errOut.String()
}

func wantLines(t *testing.T, out string, lines ...string) {
	t.Helper()
	for _, l := range lines {
		if !strings.Contains(out, l) {
			t.Errorf("output has no %q:\n%s", l, out)
		}
	}
}

func TestRun_Same(t *testing.T) {
	f := newFixture(t)
	code, out := f.run()
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	wantLines(t, out, "same     claude.plugin-dirs-env\n", "same     claude.multi-account\n", "2 same, 0 changed, 0 missing, 0 errors")

	// Whitespace, line endings and the rest of the page do not count.
	f.site.set("/docs/en/plugins.md", strings.ReplaceAll(strings.ReplaceAll(pluginPage, "\n", "\r\n"), "Set CLAUDE_CODE_PLUGIN_DIRS to", "Set  CLAUDE_CODE_PLUGIN_DIRS\tto")+"\r\n## New section\r\nnew text\r\n")
	if code, out := f.run(); code != 0 {
		t.Errorf("whitespace and another section: exit %d\n%s", code, out)
	}
}

func TestRun_Changed(t *testing.T) {
	f := newFixture(t)
	// A word changes in a subsection: the section includes it.
	f.site.set("/docs/en/plugins.md", strings.Replace(pluginPage, "loads plugins for the session", "loads plugins for every session", 1))
	code, out := f.run()
	if code != 1 {
		t.Fatalf("exit %d, want 1\n%s", code, out)
	}
	wantLines(t, out,
		"changed  claude.plugin-dirs-env  "+pluginURL+`  "Load plugins from an environment variable"  (used by sync, env)`,
		"behavior: CLAUDE_CODE_PLUGIN_DIRS loads plugins for the session",
		"hash now: sha256:",
		"diff:\n",
		"- The variable loads plugins for the session.",
		"+ The variable loads plugins for every session.",
		"same     claude.multi-account",
		"1 same, 1 changed, 0 missing, 0 errors",
	)
	if strings.Contains(out, "- Set CLAUDE_CODE_PLUGIN_DIRS") {
		t.Errorf("the diff lists an unchanged line:\n%s", out)
	}

	// Without a recorded text, the section is printed instead of a diff.
	if err := os.Remove(filepath.Join(f.dir, "sections", "claude.plugin-dirs-env.md")); err != nil {
		t.Fatal(err)
	}
	code, out = f.run()
	if code != 1 {
		t.Fatalf("exit %d, want 1", code)
	}
	wantLines(t, out, "no recorded text for a diff; the section now:", "The variable loads plugins for every session.")
}

func TestRun_Missing(t *testing.T) {
	tests := []struct {
		name   string
		change func(s *site)
		reason string
	}{
		{"page gone", func(s *site) { delete(s.files, "/docs/en/plugins.md") }, pluginURL + ": the page is gone"},
		{"page 410", func(s *site) { s.codes["/docs/en/plugins.md"] = http.StatusGone }, "the page is gone"},
		{"heading renamed", func(s *site) {
			s.files["/docs/en/plugins.md"] = strings.Replace(pluginPage, "## Load plugins from an environment variable", "## Load plugins from the environment", 1)
		}, `section "Load plugins from an environment variable": no heading with this text`},
		{"heading twice", func(s *site) {
			s.files["/docs/en/plugins.md"] = pluginPage + "\n## Load plugins from an environment variable\nagain\n"
		}, "more than one heading with this text"},
		{"heading moved into a code block", func(s *site) {
			s.files["/docs/en/plugins.md"] = strings.Replace(pluginPage, "## Load plugins from an environment variable", "```md\n## Load plugins from an environment variable\n```", 1)
		}, "no heading with this text"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			f.site.mu.Lock()
			tt.change(f.site)
			f.site.mu.Unlock()
			code, out := f.run()
			if code != 1 {
				t.Fatalf("exit %d, want 1\n%s", code, out)
			}
			wantLines(t, out, "missing  claude.plugin-dirs-env", tt.reason, "(used by sync, env)", "1 same, 0 changed, 1 missing, 0 errors")
		})
	}
}

func TestRun_CouldNotCheck(t *testing.T) {
	t.Run("server error", func(t *testing.T) {
		f := newFixture(t)
		f.site.codes["/docs/en/plugins.md"] = http.StatusServiceUnavailable
		code, out := f.run()
		if code != 2 {
			t.Fatalf("exit %d, want 2\n%s", code, out)
		}
		wantLines(t, out, "error    claude.plugin-dirs-env: "+pluginURL+": HTTP 503", "0 missing, 1 errors")
	})
	t.Run("redirect to another site", func(t *testing.T) {
		f := newFixture(t)
		f.site.moved["/docs/en/plugins.md"] = "https://example.com/plugins.md"
		code, out := f.run()
		if code != 2 {
			t.Fatalf("exit %d, want 2\n%s", code, out)
		}
		wantLines(t, out, "redirect to https://example.com/plugins.md, outside the docs sites")
	})
	t.Run("index unreadable", func(t *testing.T) {
		f := newFixture(t)
		f.site.codes["/docs/llms.txt"] = http.StatusBadGateway
		code, out := f.run()
		if code != 2 {
			t.Fatalf("exit %d, want 2\n%s", code, out)
		}
		wantLines(t, out, "error    index code.claude.com:", "same     claude.plugin-dirs-env")
		if strings.Contains(out, "not in its site's llms.txt") {
			t.Errorf("an unread index makes pages look unlisted:\n%s", out)
		}
	})
}

func TestRun_FollowsRedirectWithinSite(t *testing.T) {
	f := newFixture(t)
	f.site.files["/docs/en/plugins/create.md"] = pluginPage
	f.site.moved["/docs/en/plugins.md"] = "https://" + host + "/docs/en/plugins/create.md"
	if code, out := f.run(); code != 0 {
		t.Errorf("exit %d\n%s", code, out)
	}
}

func TestRun_IndexChanges(t *testing.T) {
	f := newFixture(t)
	f.site.set("/docs/llms.txt", "- [Plugins]("+pluginURL+"): x\n- [Agent view](https://"+host+"/docs/en/agent-view.md): new\n")
	code, out := f.run()
	if code != 1 {
		t.Fatalf("exit %d, want 1\n%s", code, out)
	}
	wantLines(t, out,
		"new page https://"+host+"/docs/en/agent-view.md",
		"gone page "+authURL,
		// The page still answers, but the site no longer lists it: worth a look.
		"same     claude.multi-account\n         "+authURL+" is not in its site's llms.txt",
	)

	// Recording takes the new list as the baseline.
	if code, out := f.run("-record"); code != 1 {
		t.Fatalf("record: exit %d, want 1 for the unlisted page\n%s", code, out)
	}
	f.site.set("/docs/llms.txt", "- [Plugins]("+pluginURL+"): x\n- [Agent view](https://"+host+"/docs/en/agent-view.md): new\n- [Authentication]("+authURL+"): back\n")
	code, out = f.run()
	wantLines(t, out, "new page "+authURL)
	if strings.Contains(out, "agent-view") {
		t.Errorf("a recorded page reported again:\n%s", out)
	}
	if code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
}

func TestRun_NoRecordedIndex(t *testing.T) {
	f := newFixture(t)
	if err := os.RemoveAll(filepath.Join(f.dir, "index")); err != nil {
		t.Fatal(err)
	}
	code, out := f.run()
	if code != 2 {
		t.Fatalf("exit %d, want 2\n%s", code, out)
	}
	wantLines(t, out, "no recorded page list for code.claude.com; run with -record")
}

// TestRun_RecordNeverWritesDocsTOML: -record writes sections/ and index/ only; the hashes in
// docs.toml change by hand, after the maintainer checked squadrn against the new text.
func TestRun_RecordNeverWritesDocsTOML(t *testing.T) {
	f := newFixture(t)
	path := filepath.Join(f.dir, "docs.toml")
	before, _ := os.ReadFile(path)
	f.site.set("/docs/en/plugins.md", strings.Replace(pluginPage, "session.", "sessions.", 1))
	code, out := f.run("-record")
	if code != 1 {
		t.Fatalf("exit %d, want 1: the dep still differs from docs.toml\n%s", code, out)
	}
	wantLines(t, out, "Update the hash and verified date of each changed dep in docs.toml")
	after, _ := os.ReadFile(path)
	if !bytes.Equal(before, after) {
		t.Error("docs.toml was written")
	}
	text, _ := os.ReadFile(filepath.Join(f.dir, "sections", "claude.plugin-dirs-env.md"))
	if !strings.Contains(string(text), "for the sessions.") {
		t.Errorf("recorded section = %q", text)
	}
	// docs.toml still has the old hash: the next run says the recorded text is ahead of it.
	code, out = f.run()
	if code != 1 {
		t.Fatalf("exit %d", code)
	}
	wantLines(t, out, "sections/claude.plugin-dirs-env.md already holds this text; docs.toml's hash is older")
	// The page changes again: the diff is against a text docs.toml does not vouch for.
	f.site.set("/docs/en/plugins.md", strings.Replace(pluginPage, "session.", "agents.", 1))
	_, out = f.run()
	wantLines(t, out, "diff against sections/claude.plugin-dirs-env.md, which does not match docs.toml's hash:", "- The variable loads plugins for the sessions.", "+ The variable loads plugins for the agents.")
}

func TestRun_Usage(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run(context.Background(), []string{"extra"}, &out, &errOut, nil); code != 2 {
		t.Errorf("an argument: exit %d", code)
	}
	if code := run(context.Background(), []string{"-dir", t.TempDir()}, &out, &errOut, nil); code != 2 || !strings.Contains(errOut.String(), "docs.toml") {
		t.Errorf("no docs.toml: exit %d, %s", code, errOut.String())
	}
}

// TestRun_ChangeAndErrorTogether: an error elsewhere does not hide a change (exit 1|2).
func TestRun_ChangeAndErrorTogether(t *testing.T) {
	f := newFixture(t)
	f.site.set("/docs/en/plugins.md", strings.Replace(pluginPage, "session.", "sessions.", 1))
	f.site.mu.Lock()
	f.site.codes["/docs/en/authentication.md"] = http.StatusTooManyRequests
	f.site.mu.Unlock()
	code, out := f.run()
	if code != exitChanged|exitUnchecked {
		t.Fatalf("exit %d, want 3\n%s", code, out)
	}
	wantLines(t, out, "changed  claude.plugin-dirs-env", "error    claude.multi-account")
}

func TestRun_UnsortedRecordedIndex(t *testing.T) {
	f := newFixture(t)
	path := filepath.Join(f.dir, "index", host+".txt")
	if err := os.WriteFile(path, []byte(pluginURL+"\n"+authURL+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out := f.run(); code != 0 {
		t.Errorf("exit %d\n%s", code, out)
	}
}

func TestRun_CommandsWithRecord(t *testing.T) {
	var out bytes.Buffer
	if code := run(context.Background(), []string{"-commands", "-record"}, &out, &out, nil); code != exitUnchecked {
		t.Errorf("exit %d: %s", code, out.String())
	}
}
