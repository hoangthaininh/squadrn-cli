#!/bin/sh
set -eu
cat > math.go <<'SRC'
package math

// Add returns the sum of a and b.
func Add(a, b int) int { return a + b }
SRC
