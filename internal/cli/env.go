package cli

import (
	"os"
	"slices"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hoangthaininh/squadrn-cli/internal/agent"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

// formatFlag is the value of env --format.
// formatChoices are the values of sqd env --format.
var formatChoices = []string{"sh", "fish", "json"}

type formatFlag string

func (f *formatFlag) String() string { return string(*f) }
func (f *formatFlag) Type() string   { return "syntax" }

func (f *formatFlag) Set(v string) error {
	if slices.Contains(formatChoices, v) {
		*f = formatFlag(v)
		return nil
	}
	return choiceError{msg.Text("usage.format_choices", nil), formatChoices}
}

func (a *app) newEnvCmd() *cobra.Command {
	format := formatFlag("sh")
	cmd := &cobra.Command{
		Use:     "env",
		Hidden:  true, // sqd which shows the same variables; env stays for eval "$(sqd env)" (ADR 0044)
		Short:   msg.Text("help.env.short", nil),
		Example: msg.Text("help.env.examples", nil),
		Args:    unknownCommand,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if a.json && format != "json" && cmd.Flags().Changed("format") {
				// Either output is what a script reads; printing one of them silently is a guess.
				return usageWhy(cmd, msg.Text("usage.flags_exclusive", map[string]string{"flags": joinAnd([]string{"--json", "--format " + string(format)})}),
					msg.Text("usage.why_flags_exclusive", nil))
			}
			if format == "json" {
				a.json = true
			}
			return a.runEnv(string(format))
		},
	}
	cmd.Flags().Var(&format, "format", msg.Text("help.flag.format", nil))
	a.jsonFlag(cmd)
	return cmd
}

func (a *app) jsonFlag(cmd *cobra.Command) {
	cmd.Flags().BoolVar(&a.json, "json", false, msg.Text("help.flag.json", nil))
}

// runEnv prints the variables the shim sets in the current directory, for every agent of its
// workspace, ready for eval. Outside every workspace it prints nothing and succeeds, so an
// .envrc with eval "$(sqd env)" keeps working there.
func (a *app) runEnv(format string) error {
	m, err := a.machine()
	if err != nil {
		return err
	}
	cwd, _ := os.Getwd()
	ws, inside := m.Resolve(cwd)
	values := map[string]*string{}
	var names []string
	if inside {
		vars := m.Env(ws)
		final := envMap(agent.Apply(os.Environ(), vars))
		for _, v := range vars {
			names = append(names, v.Name)
			if v.Value != nil {
				value := final[v.Name]
				values[v.Name] = &value
			} else {
				values[v.Name] = nil
			}
		}
	}
	p := a.printer()
	if a.json {
		data := map[string]any{"workspace": nil, "env": values}
		if inside {
			data["workspace"] = ws.Name
		}
		return p.JSON(a.command, data, nil)
	}
	sort.Strings(names)
	var b strings.Builder
	for _, name := range names {
		b.WriteString(shellLine(format, name, values[name]) + "\n")
	}
	p.Help(b.String())
	return p.Err()
}

func envMap(environ []string) map[string]string {
	m := map[string]string{}
	for _, kv := range environ {
		k, v, _ := strings.Cut(kv, "=")
		m[k] = v
	}
	return m
}

// shellLine sets or unsets one variable in the syntax of sh (and bash, zsh) or fish.
func shellLine(format, name string, value *string) string {
	if format == "fish" {
		if value == nil {
			return "set -e " + name
		}
		return "set -gx " + name + " " + fishQuote(*value)
	}
	if value == nil {
		return "unset " + name
	}
	return "export " + name + "=" + shQuote(*value)
}

func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func fishQuote(s string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(s) + "'"
}
