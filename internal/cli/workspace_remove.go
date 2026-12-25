package cli

import (
	"github.com/spf13/cobra"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
)

func (a *app) newWorkspaceRemoveCmd() *cobra.Command {
	var o removeOptions
	cmd := &cobra.Command{
		Use:     "remove <name>",
		Short:   msg.Text("help.workspace.remove.short", nil),
		Example: msg.Text("help.workspace.remove.examples", nil),
		Args: func(cmd *cobra.Command, args []string) error {
			return listedArg(cmd, args, msg.Text("usage.missing_workspace", nil), "sqd workspace list")
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.runWorkspaceRemove(cmd, args[0], o)
		},
	}
	a.removeFlags(cmd, &o)
	return cmd
}

// runWorkspaceRemove takes [workspace.<name>] and the tables under it out of the profile. The
// folder, its files and the accounts stay (ADR 0065).
func (a *app) runWorkspaceRemove(cmd *cobra.Command, name string, o removeOptions) error {
	m, err := a.profileFolder()
	if err != nil {
		return err
	}
	if _, ok := m.Profile.Workspaces[name]; !ok {
		return a.unknownWorkspace(cmd, m.Profile, name)
	}
	path, err := a.profilePath()
	if err != nil {
		return err
	}
	return a.remove(cmd.Context(), path, removal{
		kind: "workspace", name: name,
		tables: [][]string{{"workspace", name}},
		expect: func(p *profile.Profile) { delete(p.Workspaces, name) },
		done:   msg.Text("workspace.removed", map[string]string{"name": name}),
		commit: msg.Text("profile.commit_remove_workspace", map[string]string{"name": name}),
	}, o)
}
