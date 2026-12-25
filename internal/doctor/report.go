package doctor

import (
	"errors"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// ReportInfo is what a bug report says about the machine besides the checks.
type ReportInfo struct {
	Version, GOOS, GOARCH string
	Shell, Terminal       string // base names, "" when unknown
	Hostname, User        string // masked wherever they appear
	ProfileErr            error
}

// Report renders checks as a Markdown bug report with every value that could tell who the
// user is, or for whom they work, replaced (ADR 0048): account, workspace, client and
// organization names, folders, the home folder, the host and user names, email addresses,
// and anything shaped like a token. doctor never reads a secret, so none can be in checks
// (INV-6); the token patterns only guard against a value pasted into the wrong field.
func Report(checks []Check, d Deps, info ReportInfo) string {
	r := newRedactor(d, info, checks)
	var b strings.Builder
	line := func(s string) { b.WriteString(s + "\n") }
	line("## " + msg.Text("report.title", nil))
	line("")
	line(msg.Text("report.check_first", nil))
	line("")
	item := func(label, value string) {
		if value == "" {
			value = msg.Text("field.none", nil)
		}
		line("- " + label + ": " + r.mask(value))
	}
	item(msg.Text("report.squadrn", nil), info.Version)
	item(msg.Text("report.system", nil), info.GOOS+"/"+info.GOARCH)
	item(msg.Text("report.shell", nil), info.Shell)
	item(msg.Text("report.terminal", nil), info.Terminal)
	for _, it := range profileSummary(d) {
		item(it[0], it[1])
	}
	line("")
	line("### " + msg.Text("report.checks", nil))
	line("")
	line("| " + strings.Join([]string{
		msg.Text("report.column.scope", nil), msg.Text("report.column.level", nil), msg.Text("report.column.area", nil),
		msg.Text("report.column.code", nil), msg.Text("report.column.message", nil),
	}, " | ") + " |")
	line("| --- | --- | --- | --- | --- |")
	for _, c := range checks {
		code := msg.Text("field.none", nil)
		if c.Code != "" {
			code = "`" + c.Code + "`"
		}
		line("| " + strings.Join([]string{cell(r.mask(c.Scope)), c.Level, cell(r.mask(c.Area)), code, cell(r.mask(c.Message))}, " | ") + " |")
	}
	var problems []Check
	for _, c := range checks {
		if c.Problem != nil {
			problems = append(problems, c)
		}
	}
	if len(problems) > 0 {
		line("")
		line("### " + msg.Text("report.problems", nil))
		for _, c := range problems {
			what, why, _ := msg.Render(c.Problem)
			line("")
			line("- `" + c.Problem.Code + "` " + r.mask(what))
			if why != "" {
				line("  " + r.mask(why))
			}
			if command, note := msg.RunParts(c.Problem); command != "" {
				line("  " + msg.Text("hint.run", nil) + " `" + r.mask(command) + "`" + r.mask(note))
			}
		}
	}
	return b.String()
}

// profileSummary is the report's lines about the profile: what it holds, counted, never a
// name; or the code of the error that kept it from loading.
func profileSummary(d Deps) [][2]string {
	label := msg.Text("report.profile", nil)
	if d.Machine == nil {
		err := d.ProfileErr
		if err == nil {
			err = d.HostErr
		}
		return [][2]string{{label, msg.Text("report.profile_error", map[string]string{"code": errorCode(err)})}}
	}
	p := d.Machine.Profile
	accounts := map[profile.Agent]int{}
	pools, leastUsed := 0, 0
	for _, a := range p.Accounts {
		accounts[a.Agent]++
	}
	for _, ws := range p.Workspaces {
		if slices.ContainsFunc(profile.Agents(), func(a profile.Agent) bool { return len(ws.Pool(a)) > 1 }) {
			pools++
		}
		if ws.Pick == profile.PickLeastUsed {
			leastUsed++
		}
	}
	return [][2]string{
		{label, msg.Text("report.profile_schema", map[string]string{"schema": strconv.Itoa(p.Schema)})},
		{msg.Text("report.accounts", nil), msg.Text("report.account_counts", map[string]string{"claude": strconv.Itoa(accounts[profile.AgentClaude]), "codex": strconv.Itoa(accounts[profile.AgentCodex])})},
		{msg.Text("report.workspaces", nil), msg.Text("report.workspace_counts", map[string]string{
			"workspaces": strconv.Itoa(len(p.Workspaces)), "pools": strconv.Itoa(pools), "least_used": strconv.Itoa(leastUsed),
		})},
	}
}

// cell makes s safe inside a Markdown table cell.
func cell(s string) string {
	s = strings.ReplaceAll(s, "|", `\|`)
	return strings.ReplaceAll(s, "\n", " ")
}

// redactor replaces the private values of one machine with stable placeholders.
type redactor struct {
	paths []pair // longest first: folders before the home folder that holds them
	words []pair // longest first, matched as whole words
}

type pair struct{ old, new string }

var (
	emailPattern = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)+`)
	tokenPattern = regexp.MustCompile(`sk-ant-[A-Za-z0-9_-]{8,}|sk-[A-Za-z0-9_-]{20,}|gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}|xox[abprs]-[A-Za-z0-9-]{10,}|AKIA[0-9A-Z]{16}|eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}`)
)

func newRedactor(d Deps, info ReportInfo, checks []Check) redactor {
	var r redactor
	words := map[string]string{}
	if d.Machine != nil {
		p := d.Machine.Profile
		for i, name := range sortedKeys(p.Accounts) {
			words[name] = "account-" + strconv.Itoa(i+1)
		}
		for i, name := range sortedKeys(p.Workspaces) {
			ws := p.Workspaces[name]
			label := "workspace-" + strconv.Itoa(i+1)
			words[name] = label
			if ws.Client != "" {
				words[ws.Client] = "<client>"
			}
			if ws.Dir != "" {
				placeholder := "<" + label + " folder>"
				r.paths = append(r.paths, pair{ws.Dir, placeholder}, pair{xdg.Abbreviate(ws.Dir, d.Home), placeholder})
			}
		}
	}
	for _, c := range checks {
		for _, v := range c.Private {
			if v != "" {
				words[v] = "<organization>"
			}
		}
	}
	if d.Home != "" && d.Home != "/" {
		r.paths = append(r.paths, pair{d.Home, "~"})
	}
	for _, v := range []struct{ value, label string }{{info.User, "<user>"}, {info.Hostname, "<host>"}} {
		if len(v.value) > 1 {
			words[v.value] = v.label
		}
	}
	for old, repl := range words {
		r.words = append(r.words, pair{old, repl})
	}
	byLength := func(ps []pair) {
		sort.SliceStable(ps, func(i, j int) bool {
			if len(ps[i].old) != len(ps[j].old) {
				return len(ps[i].old) > len(ps[j].old)
			}
			return ps[i].old < ps[j].old
		})
	}
	byLength(r.paths)
	byLength(r.words)
	return r
}

// mask is s with every private value replaced.
func (r redactor) mask(s string) string {
	s = tokenPattern.ReplaceAllString(s, "<redacted>")
	s = emailPattern.ReplaceAllString(s, "<email>")
	for _, p := range r.paths {
		s = replaceWord(s, p.old, p.new, true)
	}
	for _, p := range r.words {
		s = replaceWord(s, p.old, p.new, false)
	}
	return s
}

// replaceWord replaces old in s where it stands whole. A name must not touch a letter,
// digit, hyphen or underscore on either side; a path must not continue a longer path before
// it, and may be followed only by a slash or a character that cannot be in a path, so the
// folder ~/work does not match inside ~/workshop.
func replaceWord(s, old, repl string, path bool) string {
	if old == "" {
		return s
	}
	var b strings.Builder
	for {
		i := strings.Index(s, old)
		if i < 0 {
			b.WriteString(s)
			return b.String()
		}
		end := i + len(old)
		var before, after bool
		if path {
			before = i == 0 || !pathByte(s[i-1])
			after = end == len(s) || s[end] == '/' || !pathByte(s[end])
		} else {
			before = i == 0 || !nameByte(s[i-1])
			after = end == len(s) || !nameByte(s[end])
		}
		if before && after {
			b.WriteString(s[:i] + repl)
		} else {
			b.WriteString(s[:end])
		}
		s = s[end:]
	}
}

func nameByte(c byte) bool {
	return c == '-' || c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}

func pathByte(c byte) bool { return nameByte(c) || c == '.' || c == '/' || c == '~' }

// errorCode is the catalog code of err, or internal.unexpected.
func errorCode(err error) string {
	var e *msg.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return "internal.unexpected"
}
