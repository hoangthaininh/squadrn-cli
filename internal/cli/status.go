package cli

import (
	"errors"
	"os"
	"reflect"
	"slices"

	"github.com/spf13/cobra"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/shim"
)

// runStatus is sqd with no argument: where the current folder stands, which account each
// agent runs with here, and the next command (ADR 0044). A machine with no profile gets the
// help, as before, since every command there starts with sqd init.
func (a *app) runStatus(cmd *cobra.Command) error {
	m, err := a.machine()
	next := ""
	var e *msg.Error
	switch {
	case errors.As(err, &e) && (e.Code == "profile.not_found" || e.Code == "state.no_home"):
		return cmd.Help()
	case errors.As(err, &e) && e.Code == "profile.no_snapshot":
		// init ran but sync never did: the folder's own profile still says where things stand.
		if m, err = a.profileFolder(); err != nil {
			return err
		}
		next = "sqd sync"
	case err != nil:
		return err
	default:
		// Agents run on the profile sync last applied; tables added since then wait for it.
		if f, ferr := a.profileFolder(); ferr == nil && !sameTables(m.Profile, f.Profile) {
			next = "sqd sync"
		}
	}
	cwd, _ := os.Getwd() // as the shim reads it: no folder resolves to no workspace
	p := a.printer()
	ws, inside := m.Resolve(cwd)
	var runs []string
	if inside {
		for _, ag := range profile.Agents() {
			if acct, ok := m.Account(ws, ag); ok {
				p.Line(whySentence(string(ag), shim.Plan{Workspace: ws, Account: acct.Name}, cwd, p.Path))
				runs = append(runs, string(ag))
			}
		}
	} else {
		p.Line(msg.Text("status.outside", map[string]string{"dir": p.Path(cwd)}))
	}
	switch {
	case next != "":
	case len(m.Profile.Accounts) == 0:
		next = a.firstAccount(m.Dirs)
	case !inside:
		next = "sqd workspace add <name>"
	case len(runs) > 0:
		self, _ := os.Executable()
		installed := a.installedAgents(m.Dirs, self)
		next = installStep(runs[0])
		if i := slices.IndexFunc(runs, func(name string) bool { return slices.Contains(installed, profile.Agent(name)) }); i >= 0 {
			next = runs[i]
		}
	}
	if next != "" {
		p.NextSteps([]string{next})
	}
	p.Line(msg.Text("status.help", nil))
	return nil
}

// sameTables reports whether two profiles have the same accounts and workspaces.
func sameTables(x, y *profile.Profile) bool {
	return reflect.DeepEqual(x.Accounts, y.Accounts) && reflect.DeepEqual(x.Workspaces, y.Workspaces)
}
