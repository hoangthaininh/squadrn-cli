package cli

import (
	"errors"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/shim"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

func (a *app) newWhichCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "which <agent>",
		Short:   msg.Text("help.which.short", nil),
		Example: msg.Text("help.which.examples", nil),
		Args:    whichArgs,
		RunE: func(_ *cobra.Command, args []string) error {
			return a.runWhich(args[0])
		},
	}
	a.jsonFlag(cmd)
	return cmd
}

// runWhich explains what the shim would do for the agent here, without running it. A shim
// already in the chain does not count: the question is about a new shell in this folder.
// A missing agent binary is reported after the explanation, which still holds: the error is
// dependency.missing, and the binary row says it is missing.
func (a *app) runWhich(name string) error {
	r := a.request(name, nil)
	getenv := r.Getenv
	r.Getenv = func(k string) string {
		if k == "SQUADRN_SHIM_DEPTH" {
			return ""
		}
		return getenv(k)
	}
	var missing error
	if r.Binary == "" {
		shimDir := ""
		if home, err := xdg.Home(getenv); err == nil {
			shimDir = agent.ShimDir(xdg.DirsFor(home, getenv))
		}
		if _, err := shim.RealBinary(name, getenv("PATH"), shimDir, r.Self); err != nil {
			missing, r.Binary = err, name // resolve the rest as if it were there
		}
	}
	pl, err := shim.Resolve(r)
	if missing != nil {
		pl.Binary = ""
	}
	var e *msg.Error
	if err != nil && pl.Reason == "" {
		return err // no profile: nothing to explain but the error
	}
	if err != nil && pl.Reason == shim.ReasonNotAllowed {
		err = nil // the answer to the question, not a failure of sqd which
	}
	if err == nil {
		err = missing
	}
	p := a.printer()
	pool := pl.Workspace.Pool(profile.Agent(name))
	final := envMap(pl.Env)
	env := map[string]*string{}
	var lines []string
	for _, v := range pl.Vars {
		if v.Value == nil {
			env[v.Name] = nil
			lines = append(lines, msg.Text("field.unset", nil)+" "+v.Name)
			continue
		}
		value := final[v.Name]
		env[v.Name] = &value
		lines = append(lines, v.Name+"="+p.Path(value))
	}
	if a.json {
		var errs []*msg.Error
		if errors.As(err, &e) {
			errs = []*msg.Error{e}
		}
		data := map[string]any{
			"agent": name, "workspace": nil, "account": nil, "real_binary": nullable(pl.Binary),
			"binary_found": pl.Binary != "",
			"env":          env, "args": nonNil(pl.Inserted), "settings_file": nil, "reason": pl.Reason,
			"pool": nonNil(pool),
		}
		if pl.Workspace.Name != "" {
			data["workspace"] = pl.Workspace.Name
		}
		if pl.Account != "" {
			data["account"] = pl.Account
		}
		if pl.SettingsFile != "" {
			data["settings_file"] = pl.SettingsFile
		}
		if jerr := p.JSON(a.command, data, errs); jerr != nil {
			return jerr
		}
		if err != nil {
			return exitCode(msg.ExitCode(e.Code))
		}
		return nil
	}
	p.Help(whySentence(name, pl, r.Cwd, p.Path) + "\n")
	none := msg.Text("field.none", nil)
	rows := [][]string{
		{msg.Text("field.workspace", nil), orNone(pl.Workspace.Name, none)},
		{msg.Text("field.account", nil), orNone(pl.Account, none)},
	}
	if len(pool) > 1 {
		rows = append(rows, []string{msg.Text("field.pool", nil), strings.Join(pool, ", ")})
	}
	rows = append(rows, [][]string{
		{msg.Text("field.binary", nil), orNone(p.Path(pl.Binary), msg.Text("field.missing", nil))},
		{msg.Text("field.settings", nil), orNone(p.Path(pl.SettingsFile), none)},
		{msg.Text("field.args", nil), orNone(strings.Join(pl.Inserted, " "), none)},
	}...)
	for i, line := range lines {
		label := ""
		if i == 0 {
			label = msg.Text("field.env", nil)
		}
		rows = append(rows, []string{label, line})
	}
	if len(lines) == 0 {
		rows = append(rows, []string{msg.Text("field.env", nil), none})
	}
	// The reason is for scripts, in the JSON; the sentence above says it in words.
	p.Table(rows[0], rows[1:])
	if pl.Reason == shim.ReasonNotAllowed {
		p.Line(msg.Text("which.allow", map[string]string{"agent": name, "workspace": pl.Workspace.Name}))
		p.Line(msg.Text("which.disable_once", map[string]string{"agent": name}))
	}
	return err
}

// whySentence says in one sentence what the shim does and why.
func whySentence(name string, pl shim.Plan, cwd string, path func(string) string) string {
	ws := pl.Workspace.Name
	switch pl.Reason {
	case shim.ReasonDisabled:
		return msg.Text("which.disabled", map[string]string{"agent": name})
	case shim.ReasonOutside:
		return msg.Text("which.outside_workspace", map[string]string{"agent": name, "dir": path(cwd)})
	case shim.ReasonNotAllowed:
		return msg.Text("which.not_allowed", map[string]string{"agent": name, "workspace": ws})
	}
	if ws == "" {
		ws = msg.Text("field.none", nil)
	}
	return msg.Text("which.workspace", map[string]string{"agent": name, "account": pl.Account, "workspace": ws})
}

func orNone(s, none string) string {
	if s == "" {
		return none
	}
	return s
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
