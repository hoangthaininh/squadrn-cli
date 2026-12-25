# 0077. Files that are gone, guesses, and shells inside a session

## Context

Trying everything a person with several accounts does, on a build of what was to become v0.8.0, turned up answers
that were wrong rather than missing:

- `sqd sync` never wrote an account's `settings.json` or `hooks.json` again once the file was gone. It took each key as
  one the user had removed (ADR 0021), while doctor and the shim kept sending the user to `sqd sync`.
- In a shell opened from a session, `sqd use` and `sqd which` named the account just picked. An agent started there
  keeps the session's account (ADR 0018).
- A command suggested after a typo changed the wrong word when the word stood twice, and offered to remove another
  account with the `--yes` of the first command still on it.

## Decision

- **A file that is gone is written again, whole.** Only a key missing from a file that is there counts as removed by
  the user.
- **`sqd use` and `sqd which` warn in a shell opened from a session** when its account is not the one a new terminal
  gets. The shim stays as ADR 0018 has it: another program's shim may sit between two of ours, and picking again in
  the middle would undo `sqd run --account`.
- **A suggested command corrects the value of the flag the error is about,** else the first word that follows no
  flag. For `remove` and `purge` it leaves out `--yes`. A suggestion shares at least one character with what was typed.
- **A workspace that waits for `sqd sync` is said to,** as an account is (ADR 0037), instead of being unknown.
- **`sqd use` says when an account does not exist,** and when the workspace has no account of the agent asked for.
- **`sqd profile pull` says that the problems are in the incoming commit** before it lists them.

## Rejected

- **Clearing `SQUADRN_SHIM_DEPTH` in the line `sqd init` adds to the shell's file.** Claude Code reads that file for the
  commands it runs, so an agent started by an agent would leave its session's account.

## Status

Accepted. Narrows ADR 0021, item 4.
