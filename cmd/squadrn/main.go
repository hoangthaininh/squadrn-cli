// Command squadrn is the single entry point of squadrn-cli, installed as squadrn and sqd.
package main

import (
	"os"

	"github.com/hoangthaininh/squadrn-cli/internal/cli"
)

func main() {
	os.Exit(run())
}

// run dispatches to the CLI; shim mode by argv[0] arrives in M3.
func run() int {
	return cli.Execute(os.Args[1:], os.Stdout, os.Stderr)
}
