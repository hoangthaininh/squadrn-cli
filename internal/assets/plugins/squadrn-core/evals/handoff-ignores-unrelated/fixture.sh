#!/bin/sh
set -eu
# The core plugin's hooks need a squadrn profile, as on a real machine: guard-workspace
# blocks every prompt without one. HOME is the run's own temporary home.
mkdir -p "$HOME/.config/squadrn/profile"
printf 'schema = 1\n' > "$HOME/.config/squadrn/profile/squadrn.toml"
cat > math.go <<'SRC'
package math

// Add returns the sum of a and b.
func Add(a, b int) int { return a + b }
SRC
