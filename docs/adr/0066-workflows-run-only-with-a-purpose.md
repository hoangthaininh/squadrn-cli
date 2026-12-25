# 0066. A workflow runs only when it has something to do

## Context

- `release-tag.yml` started on every push to `main` and skipped its job unless the commit was a release.
  Twelve of its last fourteen runs were a line "skipped" in the Actions list, on days without a release.
- `ci.yml` held the tests on macOS and Fedora, which only a tag or a manual run needs (ADR 0034,
  addendum). Every pull request showed them as a skipped job named `test (${{ matrix.name }})`.
- Those tests ran after the tag existed. On 2026-12-25 a manual run found a scenario that failed on macOS
  and had been on `main` for hours; the next release would have failed with its tag made, and a tag is
  never moved.

## Decision

1. **`make release` writes the version into `.github/release`,** in the same commit as the changelog.
   Nothing else writes that file, so a `paths` filter on it means "a release".
2. **`release-tag.yml` starts only when that file changes on `main`.** A commit that changes it and is not
   `chore(release): vX.Y.Z (#N)`, or names another version than the file, fails and makes no tag.
3. **`platforms.yml` holds the tests on macOS and Fedora and the latency on macOS.** It runs on the pull
   request of a release, by the same filter; on the tag, called by `release.yml`, which publishes nothing
   unless it and `ci.yml` pass; and by hand.
4. **One Apple silicon runner a run.** The latency there is a step of the test job, not a job of its own.
   GitHub was short of those runners on December 24 and 25: jobs waited 5 or 10 minutes, and it cancels one
   that no runner has taken after 15.
5. **`ci.yml` is Linux only** and has no "full set" any more.

`paths` filters stay out of `ci.yml`, whose check branch protection requires (ADR 0040). Neither of these two
workflows is required.

## Consequences

- An ordinary push or pull request shows `ci` alone. `bench` is still skipped on `main`: it compares with the
  branch a pull request merges into, and it stays in `ci.yml` so that a slowdown blocks the merge. Jobs a
  change does not need are skipped as before.
- A platform break shows on the release's pull request, before the merge that makes the tag.
- The platform tests run twice for each release, and the pull request may wait for macOS runners. They are
  not a required check: the maintainer looks at them before merging, and the tag must pass them anyway.
- A release pull request made without `make release` starts nothing until it changes `.github/release`.
- `gh workflow run platforms.yml --ref <branch>` replaces the manual run of `ci.yml` for platform code.

## Rejected

- **Starting `release-tag.yml` when a pull request closes.** It would be skipped for every other one.
- **A filter on `CHANGELOG.md`.** Most pull requests change it.
- **A name for the skipped job.** It would read better and still say nothing.

## Status

Accepted. Changes ADR 0034 (addendum) and ADR 0040 (the full set).
