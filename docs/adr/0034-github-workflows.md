# 0034. GitHub workflows: one gate check, lint once, release preflight and provenance

## Context

A review of `.github/` after the first release candidate found:

- **ci.yml ran everything four times.** Each of the four platform jobs ran `make check`
  (gofmt, `go mod tidy`, vet, golangci-lint, govulncheck, tests) and a cross-build of all four
  release targets. Only the tests depend on the platform. A separate coverage job then ran the
  whole race-enabled suite a fifth time.
- **Branch protection named the four matrix jobs.** Renaming or adding a job meant editing
  the ruleset in step, or pull requests would wait for checks that never come.
- **release.yml checked the tag after CI.** The tag format and on-main checks ran only after
  the whole of ci.yml, about 20 minutes, including the latency job, whose numbers mean
  nothing for a tag.
- **The Homebrew cask was pushed while the release was still a draft.** GoReleaser pushed it
  in the same run that created the draft, so the cask pointed at assets that return 404 until
  publication. A failed signature check left the release a draft and the tap broken.
- **Nothing checked the workflows themselves,** and the release had no build provenance.
- **A failed nightly fuzz run left no trace** beyond the run list.
- **The only issue template was a Markdown bug report.** Blank issues were open, and there
  was no pull request template.

## Decision

- **ci.yml**
  - `lint` runs once on Ubuntu: `make lint`, shellcheck for `install.sh` and `scripts/`, and
    `make lint-workflows`, which runs actionlint and zizmor offline, both at pinned versions.
  - `test` runs `make test` on the four platforms, plus a native build that must print its
    version. On Ubuntu the same run is `make cover`, so coverage costs no extra run.
  - `build` cross-builds the four targets with GoReleaser once, without the Go cache, and
    checks the version line.
  - `no-network`, `bench` (pull requests) and `latency` (not for tags) are unchanged.
  - A final job `ci` needs every other job. It fails when any of them failed or was
    cancelled, and passes when a job was skipped on purpose. It is the only check branch
    protection requires.
- **Makefile.** `make check` is `lint` then `test`, so a contributor runs the same steps as CI.
- **release.yml**
  - `preflight` runs first and takes seconds. It checks that the tag is a version, that it
    points at a commit on main, and, for a stable release, that the tap token is set. It also
    tells later jobs whether the release is stable.
  - `check` is ci.yml.
  - `release` runs GoReleaser to make the draft, checks the cosign signature the way
    install.sh does, attests SLSA build provenance for each archive
    (`gh attestation verify`), and publishes. It builds without the Go cache.
  - `homebrew` runs only for a stable release, after publication. It holds the only copy of
    the tap token and pushes the cask GoReleaser wrote (`skip_upload: true`, ADR-0033). It
    runs no repository code.
- **fuzz.yml.** A failed scheduled run opens an issue, or comments on the open one, from a
  job that runs no repository code.
- **Dependabot** groups minor and patch updates per ecosystem.
- **Issue forms** for bugs and feature changes, with blank issues off. A contact link sends
  security reports to private advisories. A pull request template carries the checklist of
  CONTRIBUTING.md.

## Consequences

- One push costs one lint run, one cross-build and four test runs, instead of four full
  checks plus a coverage run.
- The ruleset requires the single check `ci`. It must be updated when this lands, because the
  old contexts (`check (ubuntu)` and the other three) no longer exist.
- A wrong tag fails in seconds. Each stable release carries provenance that anyone can check
  with `gh attestation verify`.
- The tap token is exposed to one short job only.
- The deliberate exceptions zizmor reports are ignored inline, each with its reason:
  - docs-check installs the newest agents from npm unpinned, on purpose;
  - release.yml calls ci.yml by its `./` path.

## Addendum: the full platform set runs on tags

Waiting on macOS runners made every pull request slow, and once a macOS arm64 job was never
given a runner at all. The owner chose to move the platform matrix to release time:

- Pull requests and pushes to `main` run the quick set, all on Linux: `lint`, `test (ubuntu)`
  with coverage, `build`, `no-network`, `bench` (pull requests) and `latency (ubuntu-24.04)`.
- `test-platforms` (macOS Intel, macOS Apple silicon, Fedora) and `latency (macos-15)` run on
  a release tag, through release.yml's `check` job, and on demand with `workflow_dispatch`.
  A tag must pass them before anything is published.
- The trade-off: a platform-specific break reaches `main` and shows up at the next tag or
  manual run, not on its pull request. Run the workflow by hand before a change that touches
  platform code (paths, signals, file systems, the shim's exec).
- ADR-0040 lets a pull request skip the jobs its paths do not need; this trade-off stands.
