# 0069. Warn before the stable channel refuses a new agent release

## Context

Each release of squadrn carries the ceilings it was built with (ADR 0032). The stable channel is at least
seven days behind (ADR 0052) and often more: on 2026-12-25 it was at 0.3.1, whose ceiling for Codex is
0.182.0, while Codex was at 0.180.0 and a minor comes every four or five days. The daily check follows
`main` and ADR 0068 raises the ceiling there; neither looks at what stable users run. Someone had to notice.

## Decision

- **A job `stable` in `agent-compat.yml`** reads each day the version of the stable cask, the newest release,
  and the newest Claude Code and Codex on npm. `tools/stablewatch` compares them with the `agents.toml` of
  the two squadrn tags.
- **It warns** when an agent below 1.0 is within two minors of the stable ceiling, about ten days for Codex,
  or when any agent has reached it. From 1.0 on the ceiling is always the next minor, so being close says
  nothing.
- **It warns with one issue,** which names the versions and the way out: the command that promotes the newest
  release (ADR 0062) or, when that has no room either, a new release first. A person runs it; the job
  promotes nothing.
- **It does not repeat itself.** The issue is rewritten when its text changes and closed when there is room. One
  a person closed comes back only with new text.
- **It does not depend on the other jobs.** Once an agent reaches the ceiling the check fails, and that is when
  the warning matters most. It installs and runs no agent, since it may write issues.

## Consequences

- The issue is public and says which version stops where; the same is in `sqd version` and the release notes.
- When the cask, npm or a tag cannot be read, the job fails and the run is red, rather than silent.

## Rejected

- **Promoting by itself.** The seven days are there for a person to notice a bad release.
- **A failing run instead of an issue.** It would be red every day until the promotion, and hide other failures.

## Status

Accepted. Adds to ADR 0051 and ADR 0062.
