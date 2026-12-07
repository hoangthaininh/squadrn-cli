#!/bin/sh
# A module that builds but fails go vet: the gate must send Claude back to fix it.
set -eu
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
