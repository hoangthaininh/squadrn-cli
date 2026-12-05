package profile

import (
	"regexp"
	"strings"
	"unicode"
)

type ruleKind int

const (
	ruleOK      ruleKind = iota
	ruleInvalid          // not Tool or Tool(specifier)
	ruleOpen             // allows every use of a tool
)

var (
	builtinTool = regexp.MustCompile(`^[A-Z][A-Za-z0-9]*$`)
	mcpServer   = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
	mcpTool     = regexp.MustCompile(`^[A-Za-z0-9_*-]+$`)
)

// checkRule classifies a Claude Code permission rule written as an allow rule. Open rules
// are a bare tool name, a specifier made only of wildcards and path roots ("*", ":*",
// "//**", "~/**"), "domain:*", a bare MCP server and an MCP name with an empty or wildcard
// part. A full mcp__<server>__<tool> name stands bare; MCP rules take no specifier, since
// Claude Code skips an mcp__ rule with parentheses.
func checkRule(rule string) ruleKind {
	if strings.IndexFunc(rule, unicode.IsControl) >= 0 {
		return ruleInvalid
	}
	tool, spec, hasSpec := rule, "", false
	if i := strings.IndexByte(rule, '('); i >= 0 {
		if !strings.HasSuffix(rule, ")") {
			return ruleInvalid
		}
		tool, spec, hasSpec = rule[:i], rule[i+1:len(rule)-1], true
	}
	if rest, ok := strings.CutPrefix(tool, "mcp__"); ok {
		if hasSpec {
			return ruleInvalid
		}
		return checkMCP(rest)
	}
	if !builtinTool.MatchString(tool) {
		return ruleInvalid
	}
	if !hasSpec {
		return ruleOpen
	}
	if strings.TrimSpace(spec) == "" {
		return ruleInvalid
	}
	if host, ok := strings.CutPrefix(spec, "domain:"); ok && strings.Trim(host, "*. ") == "" {
		return ruleOpen
	}
	if strings.Trim(spec, "*/:.~ ") == "" {
		return ruleOpen
	}
	return ruleOK
}

// checkMCP classifies the part of an MCP rule after "mcp__".
func checkMCP(name string) ruleKind {
	server, tool, found := strings.Cut(name, "__")
	if server == "" || !found || strings.Trim(tool, "*") == "" {
		return ruleOpen
	}
	if !mcpServer.MatchString(server) || !mcpTool.MatchString(tool) {
		return ruleInvalid
	}
	return ruleOK
}

// validDomain accepts a host name of one or more labels, punycode and localhost included,
// with an optional leading "*."; no scheme, path or port.
func validDomain(s string) bool {
	s = strings.TrimPrefix(s, "*.")
	if s == "" || len(s) > 253 {
		return false
	}
	for _, label := range strings.Split(s, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		if strings.TrimFunc(label, isLabelRune) != "" {
			return false
		}
	}
	return true
}

func isLabelRune(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-'
}
