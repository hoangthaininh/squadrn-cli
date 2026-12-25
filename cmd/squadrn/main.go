// Command squadrn is the single entry point of squadrn-cli, installed as squadrn and sqd.
package main

import (
	"os"
	"path/filepath"
	"slices"

	"github.com/hoangthaininh/squadrn-cli/internal/cli"
	"github.com/hoangthaininh/squadrn-cli/internal/profile"
	"github.com/hoangthaininh/squadrn-cli/internal/shim"
)

func main() {
	os.Exit(run())
}

// run picks the mode from the name the binary was called by: an agent's, through the links
// in the shim folder, runs the shim; claude-ide, the link sqd ide vscode points an
// editor at, runs the shim with the editor's Claude Code; any other name runs the CLI.
func run() int {
	name := filepath.Base(os.Args[0])
	if slices.Contains(profile.Agents(), profile.Agent(name)) {
		return shim.Main(name, cli.Version(), os.Args[1:])
	}
	if name == shim.IDEName {
		return shim.IDE(cli.Version(), os.Args[1:])
	}
	return cli.Execute(os.Args[1:], os.Stdin, os.Stdout, os.Stderr, os.Getenv)
}
