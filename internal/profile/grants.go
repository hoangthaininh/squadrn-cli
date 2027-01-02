package profile

import (
	"maps"
	"runtime"
	"slices"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

// Grant is something a profile lets agents do in a workspace that the one approved before did not,
// or an account that changes under it. An approval names each in words, which a long diff may hide
// (ADR 0089).
type Grant struct {
	Workspace string
	Kind      string // gate, allow, domain, trust_repos, cross_session, code_mode, account or safety
	Value     string // the command, rule, host, account or level; "true" for a switch
	Was       string // the account or level before
	Agent     Agent  // whose account changes
	Boxed     bool   // gate: the command runs in a sandbox
}

// goos is the system the gate runs on; tests replace it.
var goos = runtime.GOOS

// Grants lists what next lets agents do beyond old, by workspace. Without an old profile
// everything counts, but for accounts: naming them is what a profile is for.
func Grants(old, next *Profile) []Grant {
	if old == nil {
		old = &Profile{}
	}
	var out []Grant
	for _, name := range slices.Sorted(maps.Keys(next.Workspaces)) {
		was, ws := old.Workspaces[name], next.Workspaces[name]
		add := func(g Grant) {
			g.Workspace = name
			out = append(out, g)
		}
		boxed := ws.GateBoxed(goos)
		if ws.Gate.Command != "" && (ws.Gate.Command != was.Gate.Command || !boxed && was.GateBoxed(goos)) {
			add(Grant{Kind: "gate", Value: ws.Gate.Command, Boxed: boxed})
		}
		for _, list := range []struct {
			kind     string
			was, now []string
		}{{"allow", was.Agent.Allow, ws.Agent.Allow}, {"domain", was.Agent.Domains, ws.Agent.Domains}} {
			for _, v := range list.now {
				if !slices.Contains(list.was, v) {
					add(Grant{Kind: list.kind, Value: v})
				}
			}
		}
		for _, sw := range []struct {
			kind     string
			was, now bool
		}{
			{"trust_repos", was.Agent.TrustRepos, ws.Agent.TrustRepos}, {"cross_session", was.Agent.CrossSession, ws.Agent.CrossSession},
			{"code_mode", was.Agent.CodeMode, ws.Agent.CodeMode},
		} {
			if sw.now && !sw.was {
				add(Grant{Kind: sw.kind, Value: "true"})
			}
		}
		for _, a := range Agents() {
			if from, to := was.Default(a), ws.Default(a); from != "" && to != "" && from != to {
				add(Grant{Kind: "account", Value: to, Was: from, Agent: a})
			}
		}
		if from, to := was.SafetyLevel(), ws.SafetyLevel(); to.Below(from) {
			add(Grant{Kind: "safety", Value: string(to), Was: string(from)})
		}
	}
	return out
}

// Text says what the grant is, as the end of a sentence that starts with the workspace.
func (g Grant) Text() string {
	switch g.Kind {
	case "gate":
		if g.Boxed {
			return msg.Text("grant.gate_sandboxed", map[string]string{"value": g.Value})
		}
		return msg.Text("grant.gate", map[string]string{"value": g.Value})
	case "allow":
		return msg.Text("grant.allow", map[string]string{"value": g.Value})
	case "domain":
		return msg.Text("grant.domain", map[string]string{"value": g.Value})
	case "trust_repos":
		return msg.Text("grant.trust_repos", nil)
	case "cross_session":
		return msg.Text("grant.cross_session", nil)
	case "code_mode":
		return msg.Text("grant.code_mode", nil)
	case "account":
		return msg.Text("grant.account", map[string]string{"agent": string(g.Agent), "value": g.Value, "was": g.Was})
	}
	return msg.Text("grant.safety", map[string]string{"value": g.Value, "was": g.Was})
}
