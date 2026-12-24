# 0058. sync shows what changed in a local profile's AGENTS.md

## Context

A profile without a trusted commit, or one with no remote and uncommitted changes, is approved
by `sqd sync` itself: it prints the lines of `squadrn.toml` changed since the last snapshot and
asks (ADR 0037, ADR 0054). The profile's `AGENTS.md` is applied in the same run: sync copies it
to every Codex account as its global instructions. Of that change sync showed only the path of
each copy in the plan, so a person approved text for an agent without seeing it. ADR 0054 noted
this and left it.

sync also read the file apart from the content it asked about, so an edit in between could be
applied.

## Decision

- When `AGENTS.md` of such a profile differs from the approved copy, sync prints
  `Changes to approve in {path}:` (`profile.changes`) with the path of `AGENTS.md` and its changed
  lines, after those of `squadrn.toml`, in the same form. Adding the file shows all its lines,
  removing it shows them removed. The question is the same: the plan's, or
  `profile.approve_confirm` when the plan is empty; `--yes` approves.
- The approved snapshot gains `approved/<key>/AGENTS.md`, absent when the profile has none. Only
  sync reads it; the shim, the launcher and the hooks do not.
- sync reads both files once, and applies and records those bytes.

## Consequences

- The first sync after an update shows the whole `AGENTS.md` of a local profile once, since older
  snapshots do not hold it, and asks even when nothing else changes. A script that runs
  `sqd sync` on such a profile without `--yes` stops there once.
- It is shown whether or not the profile has a Codex account, so an account added later never
  gets text nobody saw.
- `policies/` is not shown: sync applies nothing from it.
- doctor's `profile.not_synced` still compares only `squadrn.toml` for a local profile (ADR 0054).
- Observable: output of `sqd sync` and `--dry-run` for a local profile with an `AGENTS.md`; no new
  string, code or flag. Tests: `sync_local_profile_asks`, `TestSnapshot_RoundTripPerProfileFolder`.

## Rejected

- **Comparing with the copy in a Codex account.** Accounts can differ, a new one has none, and a
  user may have edited it; none of these says what was approved.
- **Staying quiet when the older snapshot has no copy.** The text on disk may have changed since
  the last sync, and this is the only place that would say so.

## Status

Accepted. Extends ADR 0037 and ADR 0054.
