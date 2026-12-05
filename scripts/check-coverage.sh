#!/usr/bin/env bash
# Checks statement coverage against the spec's thresholds: 85% for each critical package
# that exists, 75% for the whole project. Usage: check-coverage.sh <coverprofile>
set -euo pipefail

profile=${1:?usage: check-coverage.sh <coverprofile>}
module=$(go list -m)

# A profile from several test binaries repeats blocks; a block counts once, covered if any
# binary ran it.
awk -v module="$module/" -v critical="internal/xdg internal/profile internal/shim internal/hook internal/state internal/secret" '
  NR == 1 { next }
  {
    split($1, loc, ":"); file = loc[1]; sub("^" module, "", file)
    pkg = file; sub("/[^/]*$", "", pkg)
    key = $1
    if (!(key in stmts)) { stmts[key] = $2; owner[key] = pkg }
    if ($3 > 0) hit[key] = 1
  }
  END {
    for (k in stmts) {
      total[owner[k]] += stmts[k]; all += stmts[k]
      if (k in hit) { covered[owner[k]] += stmts[k]; allCovered += stmts[k] }
    }
    failed = 0
    n = split(critical, pkgs, " ")
    for (i = 1; i <= n; i++) {
      p = pkgs[i]
      if (!(p in total)) continue
      pct = 100 * covered[p] / total[p]
      status = "ok  "; if (pct < 85) { status = "FAIL"; failed = 1 }
      printf "%s %-20s %5.1f%% (min 85%%)\n", status, p, pct
    }
    pct = all ? 100 * allCovered / all : 0
    status = "ok  "; if (pct < 75) { status = "FAIL"; failed = 1 }
    printf "%s %-20s %5.1f%% (min 75%%)\n", status, "total", pct
    exit failed
  }' "$profile"
