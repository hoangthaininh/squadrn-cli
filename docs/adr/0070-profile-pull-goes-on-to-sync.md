# 0070. profile pull goes on to sync

## Context

`sqd profile pull` asked `Apply 1 new profile commit?`, and after a yes nothing was applied: agents keep the
approved snapshot until `sqd sync` (ADR 0037). It ended with `Next: sqd sync --dry-run`, so taking in a change
someone else made took three commands and three looks at the same change.

## Decision

- **On a terminal, `sqd profile pull` goes on to sync** once new commits are approved. There is no extra
  question: sync shows its plan and asks before it changes a file, as always.
- **A no to that plan keeps the approval.** The command ends with `Next: sqd sync` and exit 0, since approving is
  what it was asked for.
- **`--yes` alone approves and stops,** as before, with `Next: sqd sync --dry-run`. A script that has only
  approved so far does not start changing files. So do `--json` and `--quiet`.
- **`--sync` goes on to sync in any case,** also with nothing new to approve, so `sqd profile pull --yes --sync`
  brings a machine up to date from any state. A no, or a sync that fails, is then the command's exit code.
- `--sync` does not go with `--dry-run`, which approves nothing for sync to apply, or with `--json`, which
  prints one result: run the two commands.
- The state lock is let go between the two steps; sync takes its own.

## Consequences

- When sync has no file to change, the approved profile takes effect without a second question. The diff was
  shown and approved a moment before.
- If sync cannot go on, for example at an agent's ceiling, the commits stay approved and agents keep the
  former snapshot until `sqd sync` passes.

## Rejected

- **A question "sync now?" before the plan.** Two questions for one decision, the first without the facts.
- **`--yes` syncing too.** It would widen what existing scripts do.

## Status

Accepted. Changes the last step of `profile pull` (ADR 0024, ADR 0037).
