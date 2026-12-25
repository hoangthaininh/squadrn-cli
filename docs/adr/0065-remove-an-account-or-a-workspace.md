# 0065. account remove and workspace remove

## Context

`sqd account add` and `sqd workspace add` write the profile; nothing took anything out. Ending work with a
client meant finding every `[workspace.<name>…]` table in `squadrn.toml` by hand, then the account, then
its tier table, and `account purge` only answered `Run: sqd profile path`.

`account purge` also looked at the approved copy of the profile alone (ADR 0037), so it would delete the
folder of an account just added and not synced yet.

## Decision

- **`sqd workspace remove <name>`** takes `[workspace.<name>]` and the tables under it out of the profile.
- **`sqd account remove <name>`** takes `[account.<name>]` out. It refuses while a workspace names the account
  (`account.in_use`, with their names). The `[tier.claude.<plan>]` table goes too when no other account has
  that plan and the table still is what `account add` wrote.
- Both work as `add` does: show the lines, ask (no is the default), write, end with `Next: sqd sync`, with
  `--dry-run`, `--yes`, `--commit`, `--quiet` and `--json` (`{account|workspace, profile, table, removed,
  committed, dry_run, next}`). They change the profile only. `sqd sync` cleans up what squadrn wrote for them,
  and the account's folder, with its sign-in, stays until `sqd account purge`.
- **Every other line stays, byte for byte.** What belongs to a table and goes with it: the comment right above
  its header, the comments right after its keys, and a table under the same name written as a comment, as
  `workspace add` writes the gate. A comment set apart by blank lines, such as a section title, stays.
- **The result is checked before it is written:** it must read as exactly the old profile without that entry.
  Anything else, such as an inline table, is `profile.not_removable` and the file stays as it was. A file
  saved meanwhile is `state.file_changed`.
- **`account purge`** looks at both copies. An account still in the profile folder is `account.in_profile`, now
  with `Run: sqd account remove <name>`; one taken out but not synced is `account.removal_pending`, with
  `Run: sqd sync`.

## Consequences

- Adding and then removing gives the file back as it was, except for blank lines at its very end.
- An account picked with `sqd use` for a removed workspace stays in `selected.json`, without effect; a workspace
  added again under the same name with that account in its pool would use it.
- Sessions already open keep running, as after any sync.
- Tests: `TestPlanRemoval_KeepsEverythingElse`, `TestPlanRemoval_UndoesAppendTable`, `FuzzPlanRemoval`,
  `remove_account_and_workspace`.

## Rejected

- **Writing the profile again from what was read.** It loses comments, order and layout.
- **Removing the account together with its workspaces, or with its folder.** One command would then end work
  in several places, or delete a sign-in and its history, from one yes.
- **Renaming.** The account's folder, its sign-in and its sessions carry the name; that needs a design of its
  own.

## Status

Accepted. Changes the hint of `account.in_profile` (ADR 0024).
