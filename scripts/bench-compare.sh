#!/usr/bin/env bash
# Compares the hot-path benchmarks of this checkout with a base ref and fails when one is
# more than 20% slower with significance. A benchmark the base does not have yet is skipped.
# Usage: bench-compare.sh <base-ref>
set -euo pipefail

base=${1:?usage: bench-compare.sh <base-ref>}
benchstat="golang.org/x/perf/cmd/benchstat@v0.0.0-20261117185222-4febdb082b2c"
pattern='^(BenchmarkShimResolve|BenchmarkShimResolveLeastUsed|BenchmarkGuardBash)$'
# The packages that hold them; only their tests are built, twice (base and this checkout). A
# benchmark moved elsewhere shows up as gone below, so this list cannot go stale unnoticed.
packages=(./internal/shim ./internal/hook)
work=$(mktemp -d)
cleanup() {
  git worktree remove --force "${work:?}/base" >/dev/null 2>&1 || true
  rm -rf -- "${work:?}"
}
trap cleanup EXIT

# run writes the benchmark results of the checkout in $1 to $2; a build or test failure
# stops the script.
run() {
  (cd "$1" && go test -run '^$' -bench "$pattern" -count 10 "${packages[@]}") >"$2.raw"
  grep -E '^(Benchmark|goos|goarch|pkg|cpu)' "$2.raw" >"$2" || true
}
names() { grep -oE '^Benchmark[^ -]+' "$1" | sort -u; }

git worktree add --detach "$work/base" "$base" >/dev/null
run "$work/base" "$work/old.txt"
run . "$work/new.txt"
if ! grep -q '^Benchmark' "$work/old.txt"; then
  echo "no hot-path benchmark on $base yet; nothing to compare"
  exit 0
fi
missing=$(comm -23 <(names "$work/old.txt") <(names "$work/new.txt"))
if [ -n "$missing" ]; then
  echo "benchmarks on $base are gone from this change: $missing"
  exit 1
fi

go run "$benchstat" "$work/old.txt" "$work/new.txt"
# In the CSV, rows under a sec/op header end with the change, "+12.34%" or "~" when the
# difference is not significant, then the p-value.
go run "$benchstat" -format csv "$work/old.txt" "$work/new.txt" 2>/dev/null |
  awk -F, '
    /sec\/op/ { unit = 1; next }
    /^$/ { unit = 0 }
    unit && $1 != "geomean" {
      delta = $(NF - 1); gsub(/[%+]/, "", delta)
      if (delta ~ /^[0-9.]+$/ && delta + 0 > 20) { printf "%s is %s%% slower\n", $1, delta; slow = 1 }
    }
    END { exit slow }'
