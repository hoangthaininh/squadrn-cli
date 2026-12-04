package cli

import (
	"fmt"
	"runtime/debug"
	"strings"

	"github.com/spf13/cobra"
)

// Set at build time with -ldflags "-X github.com/hoangthaininh/squadrn-cli/internal/cli.version=...".
var (
	version string
	commit  string
	builtAt string
)

const (
	defaultVersion = "dev"
	defaultCommit  = "unknown"
	defaultBuiltAt = "unknown"

	// Catalog key version.line; moves to internal/msg with the message catalog.
	versionLine = "squadrn %s (%s, built %s)"
)

type build struct {
	version string
	commit  string
	builtAt string
}

func (b build) line() string {
	return fmt.Sprintf(versionLine, b.version, b.commit, b.builtAt)
}

// resolveBuild prefers ldflags values, then module and VCS data stamped by the go command.
func resolveBuild(ld build, info *debug.BuildInfo, ok bool) build {
	b := build{version: defaultVersion, commit: defaultCommit, builtAt: defaultBuiltAt}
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

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the squadrn version",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			info, ok := debug.ReadBuildInfo()
			b := resolveBuild(build{version: version, commit: commit, builtAt: builtAt}, info, ok)
			_, err := fmt.Fprintln(cmd.OutOrStdout(), b.line())
			return err
		},
	}
}
