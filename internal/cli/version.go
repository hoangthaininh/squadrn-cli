package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hoangthaininh/squadrn-cli/internal/compat"
	"github.com/hoangthaininh/squadrn-cli/internal/msg"
)

// Install methods, as sqd version --json names them.
const (
	methodHomebrew  = "homebrew"
	methodInstaller = "installer"
	methodSource    = "source"
)

// updateCommand is what a user runs to update, by install method (spec "Homebrew và cập
// nhật"). There is no self-update: the install script checks checksums and signatures. A
// build from source is updated the way it was built, so it has none.
func updateCommand(method, cask string) (string, bool) {
	switch method {
	case methodHomebrew:
		return msg.Text("update.homebrew", map[string]string{"cask": cask}), true
	case methodInstaller:
		return msg.Text("update.installer", nil), true
	}
	return "", false
}

// updateLine is the update hint for this install method and version, false for a build from
// source. A pre-release from the install script gets the releases page instead of the
// latest-release command, which fails while no release exists and would later downgrade it.
func updateLine(method, v, cask string) (string, bool) {
	if method == methodInstaller && strings.Contains(v, "-") {
		return msg.Text("version.update_prerelease", map[string]string{"url": msg.Text("url.releases", nil)}), true
	}
	c, ok := updateCommand(method, cask)
	if !ok {
		return "", false
	}
	return msg.Text("version.update", map[string]string{"command": c}), true
}

// installMethod tells how this binary was installed: Homebrew keeps it in its Cellar, or
// in its Caskroom for the cask the release publishes,
// whatever flags the formula built it with; a release build, from the install script,
// carries the version in ldflags; anything else (go install, go build) was built from
// source. exe is the binary with links resolved.
func installMethod(ldflagsVersion, exe string) string {
	switch {
	case strings.Contains(filepath.ToSlash(exe), "/Cellar/squadrn/"), strings.Contains(filepath.ToSlash(exe), "/Caskroom/squadrn/"),
		strings.Contains(filepath.ToSlash(exe), "/Caskroom/squadrn@latest/"):
		return methodHomebrew
	case ldflagsVersion == "":
		return methodSource
	}
	return methodInstaller
}

// homebrewCask is the cask of a Homebrew install: squadrn@latest for the latest channel's,
// squadrn for the stable one's and anything else (ADR 0052).
func homebrewCask(exe string) string {
	if strings.Contains(filepath.ToSlash(exe), "/Caskroom/squadrn@latest/") {
		return "squadrn@latest"
	}
	return "squadrn"
}

// executable is the running binary with links resolved; "" when unknown.
func executable() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		return resolved
	}
	return exe
}

type versionRange struct {
	Min     string `json:"min"`
	Max     string `json:"max"`
	Ceiling string `json:"ceiling"`
}

type versionData struct {
	Version       string                  `json:"version"`
	Commit        string                  `json:"commit"`
	BuiltAt       string                  `json:"built_at"`
	InstallMethod string                  `json:"install_method"`
	Tested        map[string]versionRange `json:"tested"`
}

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

func (a *app) newVersionCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "version",
		Short:   msg.Text("help.version.short", nil),
		Example: msg.Text("help.version.examples", nil),
		Args:    unknownCommand,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return a.runVersion(cmd)
		},
	}
	a.jsonFlag(cmd)
	return cmd
}

// runVersion prints the version, the agent releases this build was tested with, and how
// to update it given how it was installed.
func (a *app) runVersion(cmd *cobra.Command) error {
	info, ok := debug.ReadBuildInfo()
	b := resolveBuild(build{version: version, commit: commit, builtAt: builtAt}, info, ok)
	claude, _ := compat.For("claude")
	codex, _ := compat.For("codex")
	exe := executable()
	method := installMethod(version, exe)
	if a.json {
		return a.printer().JSON("version", versionData{
			Version: b.version, Commit: b.commit, BuiltAt: b.builtAt, InstallMethod: method,
			Tested: map[string]versionRange{
				"claude": {Min: claude.MinVersion, Max: claude.MaxVersion, Ceiling: claude.Ceiling},
				"codex":  {Min: codex.MinVersion, Max: codex.MaxVersion, Ceiling: codex.Ceiling},
			},
		}, nil)
	}
	lines := []string{b.line(), msg.Text("version.tested", map[string]string{
		"claude_min": claude.MinVersion, "claude_max": claude.MaxVersion,
		"codex_min": codex.MinVersion, "codex_max": codex.MaxVersion,
	}), msg.Text("version.accepted", map[string]string{
		"claude_ceiling": claude.Ceiling, "codex_ceiling": codex.Ceiling,
	})}
	if line, ok := updateLine(method, b.version, homebrewCask(exe)); ok {
		lines = append(lines, line)
	}
	_, err := fmt.Fprintln(cmd.OutOrStdout(), strings.Join(lines, "\n"))
	return stdoutErr(err)
}
