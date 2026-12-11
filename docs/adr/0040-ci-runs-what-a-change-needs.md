# 0040. CI runs what a change needs, with a cache only main writes

## Context

Measured on the runs of December 2026, before this change:

- Every pull request ran the whole quick set: lint, `test (ubuntu)` with coverage, `build`,
  `no-network`, `bench` and `latency`, about 2 minutes 10 seconds. `test (ubuntu)` set that
  time: `make cover` took about 115 of its 130 seconds.
- About 12 of the last 40 pull requests changed only ADRs, docs or settings, and still ran it
  all; changing `.mcp.json` took 2 minutes.
- The Go cache did not hold the race build. setup-go keys its cache on `go.sum` alone, every job
  shared that key, the first job to finish saved it (about 27 MB) and nothing updated it until
  `go.sum` changed. `make cover` compiled the race and coverage build from scratch each time:
  38.6 s cold against 1.6 s warm on a developer machine, with 287 MB of cache. The
  golangci-lint cache was 0 MB. Pull request caches (`refs/pull/N/merge`) took space no other
  run could read; the repository used 7.4 of its 10 GB.
- `bench-compare.sh` ran `go test -bench` on `./...`, building the tests of every package twice
  (base and head), although only `internal/shim` and `internal/hook` hold the benchmarks.

Tests read far more than Go files: `docs/spec.md`, `docs/troubleshooting.md`, `docs/reference/`,
`README.md`, `CONTRIBUTING.md`, `SECURITY.md`, `docs/getting-started.md`, `docs/profile.md`,
`install.sh`, `.goreleaser.yaml`, `schema/`, `tools/docscheck/docs.toml`, and the files embedded
from `internal/assets` and `internal/compat`. Skipping the tests for every `*.md` change, the
usual path filter, would let a break through.

## Decision

1. **A pull request runs the jobs its paths need.** A first job, `changes`, lists the paths
   with `git diff --no-renames --name-only HEAD^1 HEAD` on the merge commit (its first parent
   is the base it merges into; `--no-renames` lists both sides of a move, so a file moved onto
   the skip list still counts by the path it left) and classifies them with a few lines of awk
   in the job itself:
   - Only listed paths can skip: `docs/adr/**`, `docs/verification.md`, `AGENTS.md`,
     `CLAUDE.md`, `LICENSE`, `.mcp.json`, `.claude/**`, `.github/ISSUE_TEMPLATE/**`,
     `.github/pull_request_template.md`, `.github/dependabot.yml`. Every other path runs jobs.
   - Markdown outside `internal/` runs `test (ubuntu)` only, because tests read it. Markdown
     under `internal/` is embedded in the binary and counts as code.
   - Anything else is code: lint, test, build, no-network, latency, and bench.
   - No paths, or paths that cannot be listed, run everything. A failed `changes` job fails
     `ci` rather than skipping the rest.
   - Changing a workflow, the classifier included, is code, so a CI change proves itself.

   GitHub's own `paths` filters are not used: a workflow they skip leaves the required `ci`
   check pending forever. The single `ci` gate of ADR-0034 already counts a job skipped on
   purpose as passed.
2. **Only pull requests are filtered.** Pushes to `main`, tags (through release.yml) and manual
   runs run every job of their set. A path the classifier got wrong is caught on
   `main` minutes after the merge, and never reaches a release.
3. **Bench runs when the change can reach the benchmarks.** Its first step asks
   `go list -deps -test` for the directories of the module's packages that `internal/shim` and
   `internal/hook` import, so a new import is covered without an edit. A path under one of
   them, `go.mod`, `go.sum`, the Makefile, the bench script or ci.yml runs the comparison; an
   empty package or path list fails the step rather than skipping it. `bench-compare.sh` builds
   only those two packages; a benchmark moved elsewhere shows up as gone and fails it.
4. **A cache of their own for the two longest jobs, written only on main, once a day.** `lint`
   and `test (ubuntu)` turn off setup-go's cache and use `actions/cache/restore` and
   `actions/cache/save` (v6.1.0, pinned by commit). The keys are `go-lint-<os>-<arch>` and
   `go-cover-<os>-<arch>`, each followed by the hash of `go.mod` and `go.sum` and the UTC date,
   and a run restores the newest entry with the same prefix. The save step runs only on
   `refs/heads/main`, only after the job passed, and only when no entry for today exists yet:
   a pull request or a tag never writes a cache another run reads, and each job adds at most
   one entry a day. The lint cache also holds `~/.cache/golangci-lint`, and the golangci-lint
   action's own cache is off. The other jobs keep what they had: `build` and release.yml build
   without any cache, and the rest keep setup-go's cache, since they are not what a pull
   request waits for.
5. **Smaller fixes in ci.yml.** Every step runs as `bash -eo pipefail` (`defaults.run.shell`),
   so a failure inside a pipe fails the step; `make latency | tee` no longer hides a failed
   run. The concurrency group is the pull request's ref or else the run's id: a newer push to
   a pull request still cancels the older run, and no other run can cancel another.
6. **No nightly run of the full set.** It was proposed, to bound how long a macOS or Fedora
   break could sit on `main`, and dropped on the evidence: about 40 runs of the platform jobs
   on `main` and every pull request run before ADR-0034's addendum show no failure specific to
   one platform, and a release tag must still pass the full set before anything is published.
   The classifier and the bench check live in ci.yml, so the change adds no script and no
   workflow file.

## Consequences

- The first estimate, a code pull request in 1 minute 10 seconds to 1 minute 30 seconds, was
  wrong: it took compiling for half of `test (ubuntu)`. Measured after the change (pull
  requests 55 and 56), the warm cache saved about 15 of its 115 seconds, `bench` fell from
  72-98 to 14 seconds and `lint` from 46 to 24, and a code pull request still waited about
  2 minutes 10 seconds. See the addendum for what did shorten it.
- The trade-off of ADR-0034's addendum stands: a platform-specific break shows at the next tag
  or manual run. `gh workflow run ci.yml --ref <branch>` runs the full set on a pull request
  that touches platform code.
- The skip list must stay short and exact. A new file that tests read is safe by default, since
  only listed paths skip; listing a path that a test reads is the mistake to avoid, and main's
  run catches it.
- At most two cache entries a day (lint and cover), each up to a few hundred MB, within the
  10 GB limit; older ones fall out by least recent use. A pull request later in
  the day restores a cache built from that morning's main, which still holds the dependencies
  and the standard library.
- `actions/cache` is a new pinned action, updated by Dependabot with the others.

## Addendum: what the test job waits for

The job summary of `test (ubuntu)` now lists the ten slowest packages. On the runner,
`cmd/squadrn` took 95 of the job's 100 seconds of tests, and no other package more than 5:
its 120 testscripts run `sqd` and the fake agents about 660 times, each a race-enabled process
that writes coverage at exit, and they spend that time waiting on those processes rather
than on the CPU. `go test` runs at most as many parallel tests as there are CPUs (4 on the
runner), so `make test` and `make cover` now pass `-parallel 16` (`TEST_PARALLEL`):
`cmd/squadrn` took 34 seconds and the job 60, down from 116, so a code pull request waits
about 1 minute 20 seconds. On macOS the same package stays near 140 seconds, because the
system scans each new executable the scripts write, one at a time.

The cache restored from main holds test results as well, and `go test` reuses a result when
the files the test opened are unchanged; the files a testscript's child processes read are
not among them. The job sets `GOFLAGS=-count=1`, so every test runs on every pull request and
only compiling is reused.

`TestRun_FindsEachProblem` in `internal/doctor` and the two INV-7 crash-point tests in
`internal/state` run their cases in parallel. That took `internal/doctor` from 35 to 20 seconds
on macOS; on Linux both packages were already under 5 seconds.

