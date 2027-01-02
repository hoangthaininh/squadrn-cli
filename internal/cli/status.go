package cli

import (
	"errors"
	"os"
	"reflect"
	"slices"
	"strings"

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
	if a.unsynced() {
		next = "sqd sync"
	}
	var e *msg.Error
	switch {
	case errors.As(err, &e) && (e.Code == "profile.not_found" || e.Code == "state.no_home"):
		return cmd.Help()
	case errors.As(err, &e) && e.Code == "profile.no_snapshot":
		// init ran but sync never did: the folder's own profile still says where things stand.
		if m, err = a.profileFolder(); err != nil {
			return err
		}
	case err != nil:
		return err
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

// unsynced reports whether sqd sync is what this machine needs next: it never ran, the profile has
// other accounts or workspaces than the ones it last applied, or a workspace lacks a file its
// agent does not start without. Any other problem is for sqd doctor to explain.
func (a *app) unsynced() bool {
	m, err := a.machine()
	if err != nil {
		var e *msg.Error
		return errors.As(err, &e) && e.Code == "profile.no_snapshot"
	}
	if f, err := a.profileFolder(); err == nil && !sameTables(m.Profile, f.Profile) {
		return true
	}
	for _, ws := range m.Profile.Workspaces {
		for _, ag := range profile.Agents() {
			var e *msg.Error
			if errors.As(m.CheckSynced(ws, ag), &e) && strings.HasSuffix(e.Code, ".not_synced") {
				return true
			}
		}
	}
	return false
}

// sameTables reports whether two profiles have the same accounts and workspaces.
func sameTables(x, y *profile.Profile) bool {
	return reflect.DeepEqual(x.Accounts, y.Accounts) && reflect.DeepEqual(x.Workspaces, y.Workspaces)
}
