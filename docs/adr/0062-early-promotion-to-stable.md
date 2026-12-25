# 0062. A release can go to the stable channel early, by hand

## Context

`channel-stable.yml` promotes a release once it has been out for seven days (ADR 0052). A fix that
stable users need sooner had one way there: a person replacing the cask in the tap, past every check.
It came up with the Codex ceiling: every release so far stops `sqd sync` at Codex 0.182.0, and a
release that raises it would reach stable a week later, perhaps after Codex 0.182.0 itself.

## Decision

- `channel-stable.yml`, run by hand, takes two inputs: `tag`, the release to promote now, and
  `reason`, needed with a tag.
- Only the seven days are skipped. The release must be published, not a pre-release, newer than the
  current stable and named by no open issue labelled `regression`; otherwise the run fails and the
  tap stays as it was.
- The tap's commit says `squadrn X.Y.Z (stable, early)` with the reason in its body.
- With no tag, and on its daily schedule, the workflow does what it did.

## Consequences

- Stable users can get a fix within minutes. They then get a release that has not had its week, so
  this is for a fix that cannot wait, not a shortcut for features.
- Only people who can run the repository's workflows can do it, and the tap's history shows each use.
- The next daily run goes on from the promoted version.

## Rejected

- **A label or a changelog section that promotes by itself.** Skipping the wait should be a
  decision someone makes for one release.
- **Shorter waits for patch releases.** Most patches are not urgent, and a patch can break things too.

## Status

Accepted. Extends ADR 0052.
