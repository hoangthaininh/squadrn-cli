package cli

import (
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/secret"
	"github.com/hoangthaininh/squadrn-cli/internal/workspace"
	"github.com/hoangthaininh/squadrn-cli/internal/xdg"
)

// Tab completion (ADR 0041). Every argument and every flag that takes a value offers what it
// accepts, or says that it takes free text, so that the shell never falls back to file names
// where a file makes no sense. The answers read only the approved profile and squadrn's own
// folders: no network, no secret resolved, no agent started, and an error answers nothing.

// complete is a completion that offers values and never files.
func complete(values []cobra.Completion) ([]cobra.Completion, cobra.ShellCompDirective) {
	return values, cobra.ShellCompDirectiveNoFileComp
}

// freeText is a value the user makes up, such as a new name: nothing to offer, and no files.
var freeText = cobra.NoFileCompletions

// filePath is a value that may be a file or a URL, as init --profile takes: the shell's own
// file completion.
func filePath(*cobra.Command, []string, string) ([]cobra.Completion, cobra.ShellCompDirective) {
	return nil, cobra.ShellCompDirectiveDefault
}

// dirPath is a folder, as workspace add --dir takes.
func dirPath(*cobra.Command, []string, string) ([]cobra.Completion, cobra.ShellCompDirective) {
	return nil, cobra.ShellCompDirectiveFilterDirs
}

// choices offers a fixed list.
func choices(values ...string) cobra.CompletionFunc {
	return cobra.FixedCompletions(values, cobra.ShellCompDirectiveNoFileComp)
}

// positional answers for the n-th argument with f and offers nothing after it.
func positional(n int, f cobra.CompletionFunc) cobra.CompletionFunc {
	return func(cmd *cobra.Command, args []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
		if len(args) != n {
			return complete(nil)
		}
		return f(cmd, args, toComplete)
	}
}

// agentChoices are the agents, each with its product name.
func agentChoices(*cobra.Command, []string, string) ([]cobra.Completion, cobra.ShellCompDirective) {
	var out []cobra.Completion
	for _, ag := range profile.Agents() {
		out = append(out, cobra.CompletionWithDesc(string(ag), textsOf(ag).Product))
	}
	return complete(out)
}

// commandChoices offers the commands under the ones already typed, for sqd help.
func commandChoices(cmd *cobra.Command, args []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
	parent, rest, err := cmd.Root().Find(args)
	if err != nil || len(rest) > 0 {
		return complete(nil)
	}
	var out []cobra.Completion
	for _, c := range parent.Commands() {
		if c.IsAvailableCommand() || c.Name() == "help" {
			out = append(out, cobra.CompletionWithDesc(c.Name(), strings.TrimSuffix(c.Short, ".")))
		}
	}
	return complete(out)
}

// secretPrefixes start a secret reference; the rest is the user's own path in the backend.
func secretPrefixes(*cobra.Command, []string, string) ([]cobra.Completion, cobra.ShellCompDirective) {
	what := map[string]string{
		secret.BackendPass:        msg.Text("complete.secret.pass", nil),
		secret.BackendKeychain:    msg.Text("complete.secret.keychain", nil),
		secret.BackendOnePassword: msg.Text("complete.secret.op", nil),
		secret.BackendEnv:         msg.Text("complete.secret.env", nil),
	}
	var out []cobra.Completion
	for _, s := range secret.Prefixes() {
		out = append(out, cobra.CompletionWithDesc(s.Prefix, what[s.Backend]))
	}
	return out, cobra.ShellCompDirectiveNoFileComp | cobra.ShellCompDirectiveNoSpace
}

// accounts offers the accounts of the approved profile that keep, each described by its
// agent, plan and the workspaces that use it.
func (a *app) accounts(keep func(profile.Account) bool) cobra.CompletionFunc {
	return func(*cobra.Command, []string, string) ([]cobra.Completion, cobra.ShellCompDirective) {
		m, err := a.machine()
		if err != nil {
			return complete(nil)
		}
		var out []cobra.Completion
		for _, name := range sortedKeys(m.Profile.Accounts) {
			acct := m.Profile.Accounts[name]
			if keep != nil && !keep(acct) {
				continue
			}
			out = append(out, cobra.CompletionWithDesc(name, accountDescription(m, acct)))
		}
		return complete(out)
	}
}

// accountDescription is "claude · max · acme, globex": the agent, the plan when there is
// one, and the workspaces whose pool holds the account.
func accountDescription(m workspace.Machine, acct profile.Account) string {
	parts := []string{string(acct.Agent)}
	if acct.Plan != "" {
		parts = append(parts, acct.Plan)
	}
	var used []string
	for _, name := range sortedKeys(m.Profile.Workspaces) {
		if slices.Contains(m.Profile.Workspaces[name].Pool(acct.Agent), acct.Name) {
			used = append(used, name)
		}
	}
	if len(used) > 0 {
		parts = append(parts, strings.Join(used, ", "))
	}
	return strings.Join(parts, " · ")
}

// ofAgent keeps the accounts of one agent.
func ofAgent(ag profile.Agent) func(profile.Account) bool {
	return func(acct profile.Account) bool { return acct.Agent == ag }
}

// runAccounts offers the accounts of the agent that sqd run was given.
func (a *app) runAccounts(cmd *cobra.Command, args []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
	var keep func(profile.Account) bool
	if len(args) > 0 {
		keep = ofAgent(profile.Agent(args[0]))
	}
	return a.accounts(keep)(cmd, args, toComplete)
}

// runArgs offers the agent first; what follows -- goes to the agent, so files are fine.
func runArgs(cmd *cobra.Command, args []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
	if len(args) == 0 {
		return agentChoices(cmd, args, toComplete)
	}
	if cmd.ArgsLenAtDash() >= 0 {
		return nil, cobra.ShellCompDirectiveDefault
	}
	return complete(nil)
}

// workspaces offers the workspaces of the approved profile, each with its folder.
func (a *app) workspaces(*cobra.Command, []string, string) ([]cobra.Completion, cobra.ShellCompDirective) {
	m, err := a.machine()
	if err != nil {
		return complete(nil)
	}
	var out []cobra.Completion
	for _, name := range sortedKeys(m.Profile.Workspaces) {
		dir := xdg.Abbreviate(m.Profile.Workspaces[name].Dir, a.getenv("HOME"))
		out = append(out, cobra.CompletionWithDesc(name, dir))
	}
	return complete(out)
}

// removedAccounts offers what sqd account purge can delete: the account folders on this
// machine whose name the approved profile no longer has.
func (a *app) removedAccounts(*cobra.Command, []string, string) ([]cobra.Completion, cobra.ShellCompDirective) {
	m, err := a.machine()
	if err != nil {
		return complete(nil)
	}
	seen := map[string]bool{}
	var out []cobra.Completion
	for _, ag := range profile.Agents() {
		parent := filepath.Join(m.Homes().Root(), string(ag))
		entries, err := os.ReadDir(parent)
		if err != nil {
			continue
		}
		for _, e := range entries {
			name := e.Name()
			if _, kept := m.Profile.Accounts[name]; kept || !e.IsDir() || !profile.ValidName(name) || seen[name] {
				continue
			}
			seen[name] = true
			out = append(out, cobra.CompletionWithDesc(name, msg.Text("complete.removed", map[string]string{"agent": string(ag)})))
		}
	}
	sort.Strings(out)
	return complete(out)
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// wireCompletion gives each command of the tree its argument and flag completions, and
// every other command an empty list that keeps the shell off file names. A test walks the
// tree and fails on an argument or a value flag left without one.
func (a *app) wireCompletion(root *cobra.Command) {
	args := map[string]cobra.CompletionFunc{
		"account add":      positional(0, agentChoices),
		"account login":    positional(0, a.accounts(nil)),
		"account token":    positional(0, a.accounts(nil)),
		"account logout":   positional(0, a.accounts(nil)),
		"account adopt":    positional(0, a.accounts(workspace.Adoptable)),
		"account show":     positional(0, a.accounts(nil)),
		"account remove":   positional(0, a.accounts(nil)),
		"account purge":    positional(0, a.removedAccounts),
		"workspace add":    freeText,
		"workspace show":   positional(0, a.workspaces),
		"workspace remove": positional(0, a.workspaces),
		"which":            positional(0, agentChoices),
		"run":              runArgs,
		"start":            freeText,
	}
	flags := map[string]map[string]cobra.CompletionFunc{
		"":              {"color": choices(colorChoices...)},
		"account add":   {"auth": choices(profile.AuthNames()...), "plan": choices(profile.Plans()...), "secret": secretPrefixes, "expires": freeText},
		"account token": {"secret": secretPrefixes, "expires": freeText, "identity": freeText},
		"workspace add": {"dir": dirPath},
		"doctor":        {"workspace": a.workspaces},
		"sync":          {"workspace": a.workspaces},
		"env":           {"format": choices(formatChoices...)},
		"init":          {"profile": filePath},
		"run":           {"account": a.runAccounts},
		"start":         {"account": a.accounts(ofAgent(profile.AgentClaude))},
		"use":           {"agent": agentChoices},
	}
	for _, ag := range profile.Agents() {
		flags["workspace add"][string(ag)] = a.accounts(ofAgent(ag))
	}
	for path, f := range args {
		if cmd := findCommand(root, path); cmd != nil && cmd.ValidArgsFunction == nil && len(cmd.ValidArgs) == 0 {
			cmd.ValidArgsFunction = f
		}
	}
	// A command that takes no argument completes nothing after its name, only flags: without
	// this the shell falls back to file names, as after "sqd usage ".
	var noArgs func(*cobra.Command)
	noArgs = func(c *cobra.Command) {
		if c.ValidArgsFunction == nil && len(c.ValidArgs) == 0 {
			c.ValidArgsFunction = cobra.NoFileCompletions
		}
		for _, sub := range c.Commands() {
			noArgs(sub)
		}
	}
	noArgs(root)
	for path, set := range flags {
		cmd := findCommand(root, path)
		if cmd == nil {
			continue
		}
		for name, f := range set {
			_ = cmd.RegisterFlagCompletionFunc(name, f)
		}
	}
}

// findCommand returns the command at path under root, "" being root itself, or nil.
func findCommand(root *cobra.Command, path string) *cobra.Command {
	if path == "" {
		return root
	}
	cmd, rest, err := root.Find(strings.Fields(path))
	if err != nil || len(rest) > 0 || cmd == root {
		return nil
	}
	return cmd
}
