package shim

import (
	"os"
	"os/exec"
	"strings"
	"syscall"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/secret"
	"github.com/hoangthaininh/squadrn-cli/internal/workspace"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// maxNesting bounds how many launcher layers are peeled off one command line.
const maxNesting = 8

// Launch is the launcher that processWrapper in the account settings points to: Claude Code
// runs it with its own command line appended for every process it starts from its own
// binary (Corporate launcher). It refuses a process whose working directory belongs to
// another workspace than the session's (INV-10) and otherwise execs args unchanged. A process
// of an account that signs in with a token inherits it; the launcher reads it only when it is
// missing, as when a session's own command started the background service (ADR 0078). It never
// reads stdin and prints nothing unless it refuses.
func Launch(args []string) int {
	self, _ := os.Executable()
	cwd, _ := os.Getwd()
	pr := process{Request: Request{Environ: os.Environ(), Getenv: os.Getenv, Cwd: cwd, Self: self}, exec: syscall.Exec}
	if err := pr.launch(args); err != nil {
		return report(err, os.Getenv)
	}
	return 0
}

func (pr process) launch(args []string) error {
	args = peel(args, pr.Self)
	if len(args) == 0 {
		return nil // nothing to run; Claude Code never sends an empty command line
	}
	m, err := pr.allowed()
	if err != nil {
		return err
	}
	env := pr.Environ
	if pr.ownClaude() && len(args) > 2 && args[1] == "daemon" && args[2] == "run" {
		env = agent.Apply(env, serviceVars)
	}
	if s := missingSecret(m, pr.Getenv, args[1:]); s != nil {
		if env, err = withSecret(env, *s, pr.Getenv, secret.ForUnattended); err != nil {
			return err
		}
	}
	path := args[0]
	if !strings.ContainsRune(path, os.PathSeparator) {
		// Claude Code passes its own absolute path; look a bare name up on the PATH it gave.
		if found, err := exec.LookPath(path); err == nil {
			path = found
		}
	}
	if err := pr.exec(path, args, env); err != nil {
		return msg.IOError(msg.Text("io.run", nil), path, err)
	}
	return nil
}

// ownClaude reports whether the process belongs to the user's own ~/.claude, not to an account
// with a folder of squadrn's.
func (pr process) ownClaude() bool { return pr.Getenv("CLAUDE_CONFIG_DIR") == "" }

// serviceVars are what the background service of the user's own ~/.claude starts without: it
// hosts the sessions of every folder there, those outside every workspace too, and hands them its
// environment. A session of a workspace gets them back from its shim and its settings. So a
// process with no SQUADRN_WORKSPACE may be one of the user's own, and a profile that cannot be
// read does not stop it (ADR 0079).
var serviceVars = []agent.EnvVar{agent.Unset("SQUADRN_WORKSPACE"), agent.Unset("SQUADRN_SHIM_DEPTH"), agent.Unset(pluginDirsVar)}

// peel drops launcher layers in front of the command: the docs ask a launcher to tolerate
// being invoked from inside itself (INV-8).
func peel(args []string, self string) []string {
	selfInfo, err := os.Stat(self)
	for range maxNesting {
		if err != nil || len(args) < 3 || args[1] != "internal" || args[2] != "launch" {
			return args
		}
		fi, statErr := os.Stat(args[0])
		if statErr != nil || !os.SameFile(fi, selfInfo) {
			return args
		}
		args = args[3:]
	}
	return args
}

// allowed checks the working directory against the session (workspace.CheckSession). The
// profile is found through the session's account, so a process started with another $HOME
// is still checked against this install's profile (ADR 0043).
func (pr process) allowed() (workspace.Machine, error) {
	home, dirs, err := xdg.Session(pr.Getenv)
	if err != nil {
		return workspace.Machine{}, msg.New("state.no_home", nil)
	}
	m, err := workspace.Load(dirs, home, pr.Getenv, "")
	if err != nil {
		if pr.ownClaude() && pr.Getenv("SQUADRN_WORKSPACE") == "" {
			return workspace.Machine{Profile: &profile.Profile{}}, nil // see serviceVars
		}
		return m, err
	}
	return m, m.CheckSession(pr.Cwd, pr.Getenv)
}
