# 0068. The Codex ceiling follows the tested version

## Context

ADR 0032 lets the ceiling of a 0.x agent sit at most five minors past `max_version`, and asks to raise both
together. ADR 0051 then automated `max_version` and left the ceiling to a person. Nobody moved it: while
Codex went from 0.177 to 0.180, the ceiling stayed at 0.182.0 in every release up to v0.6.0. With a Codex
minor every four or five days, `sqd sync` was days away from stopping for every user.

## Decision

- **`tools/compatbump` raises the ceiling with `max_version` for an agent below 1.0,** to five minors past the
  release that passed: tested with 0.181.0, accepted below 0.186.0. It never lowers it, and a patch release
  leaves it alone.
- It is in the same daily pull request, noted as `- Accepts Codex below <ceiling>.` under
  `### Compatibility`. **A maintainer still decides, by merging it.**
- **From 1.0 on nothing changes.** Claude Code 2.2.0 would be a new minor, where settings and flags change, so
  its ceiling stays a person's edit. So does any release at the ceiling or past it.

## Consequences

- Each release accepts as much of Codex as ADR 0032 allows, about three weeks at the present pace.
- It reaches users only with a release, and those of the stable channel seven days later or by an early
  promotion (ADR 0062). A stable release that is weeks old can still meet its ceiling.

## Rejected

- **Raising it only when Codex is two minors away.** One more rule, and less room in each release.
- **Computing the ceiling in the binary.** ADR 0032 keeps it as data, so every reader sees one value.
- **A wider bound than five minors.** squadrn would run on releases further from any it was checked with.

## Status

Accepted. Changes ADR 0051 (who raises the ceiling) for agents below 1.0; the bound of ADR 0032 stands.
