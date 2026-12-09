package cli

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hoangthaininh/squadrn-cli/internal/compat"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

type workspaceAddOptions struct {
	dir, claude, codex string
	dryRun             bool
}

func (a *app) newWorkspaceAddCmd() *cobra.Command {
	var o workspaceAddOptions
	cmd := &cobra.Command{
		Use:     "add <name> --dir <path>",
		Short:   msg.Text("help.workspace.add.short", nil),
		Example: msg.Text("help.workspace.add.examples", nil),
		Args:    nameArg,
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.runWorkspaceAdd(cmd, args[0], o)
		},
	}
	f := cmd.Flags()
	f.StringVar(&o.dir, "dir", "", msg.Text("help.flag.dir", nil))
	f.StringVar(&o.claude, "claude", "", msg.Text("help.flag.claude", nil))
	f.StringVar(&o.codex, "codex", "", msg.Text("help.flag.codex", nil))
	f.BoolVar(&o.dryRun, "dry-run", false, msg.Text("help.flag.dry_run", nil))
	f.BoolVarP(&a.yes, "yes", "y", false, msg.Text("help.flag.yes", nil))
	f.BoolVarP(&a.quiet, "quiet", "q", false, msg.Text("help.flag.quiet", nil))
	return cmd
}

// runWorkspaceAdd appends a [workspace.<name>] table to the profile (spec "Các lệnh còn
// lại"): the folder must exist; the profile's own rules refuse a name in use, a folder
// another workspace has, and an account it does not have. Toolchains come from the
// lockfiles at the top of the folder.
func (a *app) runWorkspaceAdd(cmd *cobra.Command, name string, o workspaceAddOptions) error {
	if !profile.ValidName(name) {
		return usageWhy(cmd, msg.Text("usage.invalid_name", map[string]string{"name": name}), msg.Text("usage.why_name", nil))
	}
	if o.dir == "" {
		return usageWhy(cmd, msg.Text("usage.missing_dir", nil), msg.Text("usage.why_dir", nil))
	}
	home, err := xdg.Home(a.getenv)
	if err != nil {
		return msg.New("state.no_home", nil)
	}
	dir, err := absDir(xdg.Expand(o.dir, home))
	if err != nil {
		return usageWhy(cmd, msg.Text("usage.not_a_dir", map[string]string{"path": o.dir}), msg.Text("usage.why_dir", nil))
	}
	m, err := a.machine()
	if err != nil {
		return err
	}
	if _, ok := m.Profile.Workspaces[name]; ok {
		return usageWhy(cmd, msg.Text("usage.workspace_exists", map[string]string{"name": name}), msg.Text("usage.why_workspace_exists", nil))
	}
	path, err := a.profilePath()
	if err != nil {
		return err
	}
	p := a.printer()
	table := workspaceTable(name, xdg.Abbreviate(dir, home), o.claude, o.codex, lockfileToolchains(dir))
	if outer, ok := m.Profile.WorkspaceFor(dir); ok {
		p.Line(msg.Text("workspace.nested", map[string]string{"dir": p.Path(dir), "name": name, "outer": outer.Name}))
	}
	if ok, err := a.confirmAppend(path, table, o.dryRun); err != nil || !ok {
		return err
	}
	if err := profile.AppendTable(path, table); err != nil {
		return err
	}
	p.Line(msg.Text("workspace.added", map[string]string{"name": name}))
	p.Next("sqd sync")
	return nil
}

// absDir is path made absolute from the current folder; an error when it is not a folder.
func absDir(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", os.ErrInvalid
	}
	return abs, nil
}

// lockfileToolchains names the toolchains whose lockfile is at the top of dir, in the order
// of internal/compat/toolchains.toml.
func lockfileToolchains(dir string) []string {
	var names []string
	for _, name := range compat.ToolchainNames() {
		tc, _ := compat.ToolchainNamed(name)
		for _, lock := range tc.Lockfiles {
			if _, err := os.Stat(filepath.Join(dir, lock)); err == nil {
				names = append(names, name)
				break
			}
		}
	}
	return names
}

// workspaceTable is the TOML workspace add appends, with an agent table when the folder
// has lockfiles.
func workspaceTable(name, dir, claude, codex string, toolchains []string) string {
	keys := [][2]string{{"dir", dir}}
	if claude != "" {
		keys = append(keys, [2]string{"claude", claude})
	}
	if codex != "" {
		keys = append(keys, [2]string{"codex", codex})
	}
	table := tomlTable("workspace."+name, keys)
	if len(toolchains) == 0 {
		return table
	}
	quoted := make([]string, len(toolchains))
	for i, t := range toolchains {
		quoted[i] = tomlString(t)
	}
	return table + "\n[workspace." + name + ".agent]\ntoolchains = [" + strings.Join(quoted, ", ") + "]\n"
}
