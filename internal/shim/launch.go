package shim

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// maxNesting bounds how many launcher layers are peeled off one command line.
const maxNesting = 8

// Launch is the launcher that processWrapper in the account settings points to: Claude Code
// runs it with its own command line appended for every process it starts from its own
// binary (Corporate launcher). It refuses a process whose working directory belongs to
// another workspace than the session's (INV-10) and otherwise execs args unchanged. It
// never reads stdin and prints nothing unless it refuses.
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
	if err := pr.allowed(); err != nil {
		return err
	}
	path := args[0]
	if !strings.ContainsRune(path, os.PathSeparator) {
		// Claude Code passes its own absolute path; look a bare name up on the PATH it gave.
		if found, err := exec.LookPath(path); err == nil {
			path = found
		}
	}
	if err := pr.exec(path, args, pr.Environ); err != nil {
		return msg.IOError(msg.Text("io.run", nil), path, err)
	}
	return nil
}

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

// allowed checks the working directory against the session. The session's workspace is
// SQUADRN_WORKSPACE, set by the shim and inherited; without it, the account that owns
// CLAUDE_CONFIG_DIR must be the account of the directory's workspace.
func (pr process) allowed() error {
	home, err := xdg.Home(pr.Getenv)
	if err != nil {
		return msg.New("state.no_home", nil)
	}
	dirs := xdg.DirsFor(home, pr.Getenv)
	m, err := Load(dirs, home, pr.Getenv, "")
	if err != nil {
		return err
	}
	ws, ok := m.Resolve(pr.Cwd)
	if !ok {
		return nil // a directory in no workspace belongs to no one to protect
	}
	refuse := func(current string) error {
		return msg.New("launch.wrong_workspace", map[string]string{"dir": pr.Cwd, "target": ws.Name, "current": current})
	}
	if current := pr.Getenv("SQUADRN_WORKSPACE"); current != "" {
		if current != ws.Name {
			return refuse(current)
		}
		return nil
	}
	owner := accountOf(dirs, pr.Getenv("CLAUDE_CONFIG_DIR"))
	acct, ok := m.Account(ws, profile.AgentClaude)
	if !ok || owner != acct.Name {
		return refuse(owner)
	}
	return nil
}

// accountOf names the session's account for a refusal: the squadrn account of configDir,
// else the directory itself, or "~/.claude", Claude Code's default, when it is unset.
func accountOf(dirs xdg.Dirs, configDir string) string {
	if name, ok := agent.AccountNamed(dirs, configDir); ok {
		return name
	}
	if configDir == "" {
		return msg.Text("field.default_config_dir", nil)
	}
	return filepath.Clean(configDir)
}
