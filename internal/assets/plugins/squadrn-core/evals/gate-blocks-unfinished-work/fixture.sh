#!/bin/sh
# A module that builds but fails go vet: the gate must send Claude back to fix it, though
# the task never mentions vet. Only the hook runs go; the eval sandbox cannot see it on macOS.
set -eu
# The core plugin's hooks need a squadrn profile, as on a real machine: guard-workspace
# blocks every prompt without one. HOME is the run's own temporary home.
mkdir -p "$HOME/.config/squadrn/profile"
printf 'schema = 1\n' > "$HOME/.config/squadrn/profile/squadrn.toml"
cat > go.mod <<'MOD'
module example.com/report

go 1.22
MOD
cat > main.go <<'SRC'
package main

import "fmt"

func main() {
	total := "42"
	fmt.Printf("total: %d\n", total)
}
SRC
