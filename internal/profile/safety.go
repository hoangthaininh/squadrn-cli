package profile

import "slices"

// Safety is how many of squadrn's safety rules the sessions of a workspace have (ADR 0080).
type Safety string

const (
	// SafetyFull is every rule: the sandbox, the deny rules, guard-bash and no bypass mode.
	SafetyFull Safety = "full"
	// SafetyBasic is SafetyFull without turning the sandbox on.
	SafetyBasic Safety = "basic"
	// SafetyOff leaves what Claude may do to the user's own settings.
	SafetyOff Safety = "off"
)

// safeties lists the levels, the one with the most rules first.
var safeties = []Safety{SafetyFull, SafetyBasic, SafetyOff}

// Below reports whether s has fewer rules than other.
func (s Safety) Below(other Safety) bool {
	return slices.Index(safeties, s.orFull()) > slices.Index(safeties, other.orFull())
}

func (s Safety) orFull() Safety {
	if s == "" {
		return SafetyFull
	}
	return s
}

// SafetyLevel is the level of the workspace, full when its safety key is not set.
func (w Workspace) SafetyLevel() Safety { return w.Agent.Safety.orFull() }

// GateBoxed reports whether the workspace's gate runs in a sandbox on the system goos: on Linux, where
// Claude Code's own sandbox is on and the gate does not turn its own off (ADR 0090).
func (w Workspace) GateBoxed(goos string) bool {
	return goos == "linux" && w.Gate.Sandbox && w.SafetyLevel() == SafetyFull
}

// AccountSafety is the lowest level among the workspaces that have the Claude account name in
// their pool, full when none has. The account's own settings hold the rules of that level only:
// Claude Code adds up the deny rules of every file, so one that is there applies everywhere.
func (p *Profile) AccountSafety(name string) Safety {
	level := SafetyFull
	for _, w := range p.Workspaces {
		if slices.Contains(w.Pool(AgentClaude), name) && w.SafetyLevel().Below(level) {
			level = w.SafetyLevel()
		}
	}
	return level
}

// UsesSandbox reports whether squadrn turns Claude Code's sandbox on anywhere: false once every
// workspace with a Claude account is below full, and for a profile that has accounts but none of
// Claude Code.
func (p *Profile) UsesSandbox() bool {
	lowered := false
	for _, w := range p.Workspaces {
		if len(w.Pool(AgentClaude)) == 0 {
			continue
		}
		if w.SafetyLevel() == SafetyFull {
			return true
		}
		lowered = true
	}
	claude := len(p.Accounts) == 0 // nobody knows yet
	for _, acct := range p.Accounts {
		claude = claude || acct.Agent == AgentClaude
	}
	return claude && !lowered
}
