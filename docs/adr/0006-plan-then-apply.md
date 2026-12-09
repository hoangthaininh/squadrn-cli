# 0006. Every write command plans, then applies

## Context

squadrn writes into places the user also owns: account `settings.json`, the shell's startup
file, editor settings, the profile. A command that decides and writes in the same pass cannot
show what it is about to do, its `--dry-run` can drift from the real run, and a failure or a
crash halfway through leaves the machine in a state nobody chose. `self uninstall` must also be
able to put back everything squadrn changed.

## Decision

A command that changes the machine first builds the full list of changes, then applies it.

- Preconditions are checked first; nothing is written until every check passes.
- The plan is printed, then the user confirms once. The default answer is No for anything
  that edits the user's files. Without a terminal squadrn never asks: a missing `--yes` stops
  with exit 2 and names the flag. Deleting data that cannot be recovered, as in
  `account purge`, needs the account's name typed in full.
- `--dry-run` prints the same plan and stops, so it never differs from the real run.
- Adapters return `state.Change` values from `Plan`; `state.Reconcile` compares them with the
  manifest and the disk, and `Plan.Apply` writes them.
- Every file or key created or changed goes into `manifest.json` with its hashes before and
  after and the location of its backup. A file the user changed since squadrn wrote it is
  not overwritten silently.
- Writes are atomic: a temporary file in the same folder, `fsync`, rename over the target,
  `fsync` of the parent.
- `Apply` keeps an intent journal (`journal.json`) listing every change before the first
  write. The next write command finishes or reports a leftover journal before anything else,
  so a crash leaves each file old or new (INV-7). An ordinary error stops at the failing file,
  records what was applied, and reports `state.io_failed`, or `state.file_changed` when the
  file was saved in the meantime.
- Ctrl+C stops at a step boundary with exit 130.

## Consequences

- `sync` is the full form: lock, journal, plan, confirm, `Apply`, manifest. Sync's plan is
  deterministic for the same inputs (INV-4) and empty on a second run (INV-3).
- `account add` and `workspace add` plan by printing the TOML table they will append; the
  append itself is a validated atomic write (ADR 0013), not a manifest entry.
- The code differs from one line of the spec, which says every command that changes the
  machine takes `--dry-run`: `sync`, `account add`, `workspace add`, `account purge`,
  `ide vscode install` and `uninstall`, and `self uninstall` do; `init` and `profile pull` show
  what they will do and ask, but have no `--dry-run`, matching the spec's command tree.
- Edits outside `Apply`, such as the PATH line and editor settings, are saved to the manifest
  as they are made (ADR 0024, ADR 0025).
- ADR 0010 adds `plan.machine` and `apply.recovery_conflict` and sets when squadrn asks;
  ADR 0011 refines `--quiet` and the cancel message; ADR 0012 adds the I/O error codes;
  ADR 0021 sets what sync keeps, regenerates and records.

## Status

Accepted, 2026-12-02, recorded from the design spec.
