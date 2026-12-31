package cli

import (
	"os"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/shim"
	"github.com/hoangthaininh/squadrn-cli/internal/workspace"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// machine loads the approved profile agents run on, as the shim does.
func (a *app) machine() (workspace.Machine, error) {
	home, err := xdg.Home(a.getenv)
	if err != nil {
		return workspace.Machine{}, msg.New("state.no_home", nil)
	}
	m, err := workspace.Load(xdg.DirsFor(home, a.getenv), home, a.getenv, Version())
	if err == nil && m.Adopted != "" { // its environment names the launcher
		self, _ := os.Executable()
		m.Host.Binary = shim.HookBinary(self, a.getenv("PATH"))
	}
	return m, err
}

// sessionMachine is machine for a command that a session runs, such as apiKeyHelper: the
// folders come through the session's account, whatever $HOME it has (ADR 0043).
func (a *app) sessionMachine() (workspace.Machine, error) {
	home, dirs, err := xdg.Session(a.getenv)
	if err != nil {
		return workspace.Machine{}, msg.New("state.no_home", nil)
	}
	return workspace.Load(dirs, home, a.getenv, Version())
}

// profileFolder loads squadrn.toml in the profile folder as it is, for the commands that
// add to it or list it (ADR 0037).
func (a *app) profileFolder() (workspace.Machine, error) {
	home, err := xdg.Home(a.getenv)
	if err != nil {
		return workspace.Machine{}, msg.New("state.no_home", nil)
	}
	return workspace.LoadFolder(xdg.DirsFor(home, a.getenv), home, a.getenv, Version())
}

// request is a shim request for agent from the current directory of this process.
func (a *app) request(agentName string, args []string) shim.Request {
	r := shim.NewRequest(agentName, Version(), args)
	r.Getenv = a.getenv
	return r
}
