#!/bin/sh
# A small repository with one commit and work in progress.
set -eu
git init -q
cat > sum.go <<'SRC'
package sum

// Sum adds the numbers in xs.
func Sum(xs []int) int {
	total := 0
	for _, x := range xs {
		total += x
	}
	return total
}
SRC
printf 'module example.com/sum\n\ngo 1.22\n' > go.mod
git add -A
git -c user.name=eval -c user.email=eval@example.com commit -qm "feat(sum): add Sum"
