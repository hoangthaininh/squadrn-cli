// Command squadrn is the single entry point of squadrn-cli, installed as squadrn and sqd.
package main

import (
	"os"

	"github.com/hoangthaininh/squadrn-cli/internal/cli"
)

func main() {
	os.Exit(run())
}

// run dispatches to the CLI; shim mode, selected by argv[0], comes with the shim package.
func run() int {
	return cli.Execute(os.Args[1:], os.Stdin, os.Stdout, os.Stderr, os.Getenv)
}
