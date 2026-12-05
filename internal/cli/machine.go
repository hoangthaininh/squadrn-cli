package cli

import (
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/shim"
	"github.com/hoangthaininh/squadrn-cli/internal/workspace"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// machine loads the profile this machine uses, as the shim does.
func (a *app) machine() (workspace.Machine, error) {
	home, err := xdg.Home(a.getenv)
	if err != nil {
		return workspace.Machine{}, msg.New("state.no_home", nil)
	}
	return workspace.Load(xdg.DirsFor(home, a.getenv), home, a.getenv, Version())
}

// request is a shim request for agent from the current directory of this process.
func (a *app) request(agentName string, args []string) shim.Request {
	r := shim.NewRequest(agentName, Version(), args)
	r.Getenv = a.getenv
	return r
}
