package cli

import (
	"fmt"
	"runtime/debug"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

// Set at build time with -ldflags "-X github.com/hoangthaininh/squadrn-cli/internal/cli.version=...".
var (
	version string
	commit  string
	builtAt string
)

type build struct {
	version string
	commit  string
	builtAt string
}

func (b build) line() string {
	return msg.Text("version.line", map[string]string{"version": b.version, "commit": b.commit, "date": b.builtAt})
}

// resolveBuild prefers ldflags values, then module and VCS data stamped by the go command.
func resolveBuild(ld build, info *debug.BuildInfo, ok bool) build {
	unknown := msg.Text("version.unknown", nil)
	b := build{version: msg.Text("version.dev", nil), commit: unknown, builtAt: unknown}
	if ok && info != nil {
		if v := info.Main.Version; v != "" && v != "(devel)" {
			b.version = strings.TrimPrefix(v, "v")
		}
		var revision, modified string
		for _, s := range info.Settings {
			switch s.Key {
			case "vcs.revision":
				revision = s.Value
			case "vcs.time":
				b.builtAt = s.Value
			case "vcs.modified":
				modified = s.Value
			}
		}
		if revision != "" {
			b.commit = revision
			if modified == "true" {
				b.commit += "-dirty"
			}
		}
	}
	if ld.version != "" {
		b.version = ld.version
	}
	if ld.commit != "" {
		b.commit = ld.commit
	}
	if ld.builtAt != "" {
		b.builtAt = ld.builtAt
	}
	return b
}

// Version is the version of this binary: ldflags, then module data, else "dev". It names
// the core plugin folder the shim unpacks.
func Version() string {
	info, ok := debug.ReadBuildInfo()
	return resolveBuild(build{version: version, commit: commit, builtAt: builtAt}, info, ok).version
}

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "version",
		Short:   msg.Text("help.version.short", nil),
		Example: msg.Text("help.version.examples", nil),
		Args:    unknownCommand,
		RunE: func(cmd *cobra.Command, _ []string) error {
			info, ok := debug.ReadBuildInfo()
			b := resolveBuild(build{version: version, commit: commit, builtAt: builtAt}, info, ok)
			_, err := fmt.Fprintln(cmd.OutOrStdout(), b.line())
			return stdoutErr(err)
		},
	}
}
