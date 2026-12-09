# 0008. The profile is declarative and sync converges the machine to it

## Context

`squadrn.toml` describes the accounts, workspaces and tiers a machine should have. Users edit
it by hand, keep comments in it and order its tables their own way, and review changes with
git. An earlier design had `workspace remove` and `account remove` commands. Removing a TOML
table while keeping every comment and the user's layout is hard to get right, and adds little:
deleting a few lines in an editor is easy, and the change still has to be reviewed and
committed.

Commands that rewrite the file would also lose those comments and that order, since a TOML
library writes the document back in its own form.

## Decision

The profile is declarative. The user changes it, and `sqd sync` makes the machine match it.

- There is no command that deletes a table from the profile: no `workspace remove`, no
  `account remove`, and no `RemoveTable` in package `profile`. `create`, `delete` and
  `remove` are not command verbs.
- Commands that add to the profile, `account add` and `workspace add`, never rewrite it. They
  show the table, ask, and append it to the end of the file through `profile.AppendTable`,
  which validates the whole new content first and leaves every other byte as it was. They
  never change an existing table and never commit.
- `sync` plans what the profile declares, then `state.Reconcile` compares that with the
  manifest and the disk. What the manifest holds and the profile no longer declares (a
  subagent, an account `settings.json` key, a dropped workspace layer, a Codex file, a shared
  skill) is cleaned up, but only inside account folders, workspace folders and
  `~/.agents/skills/squadrn-*`.
- Account folders are never deleted by `sync`, because they hold the agent's login and session
  history. `sqd account purge <name>` deletes one only after the account is gone from the
  profile, advises `account logout` first, and needs the name typed in full. With no folder
  left it says so and exits 0.
- squadrn never edits the profile on its own. The spec plans schema migration as a separate
  command with `--dry-run`; with only schema 1 so far, no such command exists yet.

## Consequences

- To remove a workspace or an account, the user edits `squadrn.toml`, commits, and runs
  `sqd sync`; then, for an account, `sqd account purge`.
- Comments and table order survive every squadrn command.
- `sync` is idempotent (INV-3) and its plan depends only on its inputs (INV-4), so running it
  again is always safe.
- Data that cannot be recovered is never removed as a side effect of a profile edit.
- ADR 0013 sets how `AppendTable` writes. ADR 0021 sets what sync keeps when the user changed
  a file or key, and which squadrn-owned paths stay outside the manifest.

## Status

Accepted, 2026-12-02, recorded from the design spec.
