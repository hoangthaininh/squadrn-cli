# 0049. `sqd use --continue --pick`, and `sqd help --json`

## Context

- `sqd use <account> --continue` resumes the newest transcript of the current folder from
  the account used before (ADR 0039). When two sessions ran in one folder, the newest is not
  always the one that hit the limit, and there was no way to choose.
- Scripts and agents that build an `sqd` command line read `--help` text, which is made
  for people and changes with wording.

## Decision

- **`--pick`.** With `--continue`, `sqd use <account> --continue --pick` lists up to 10
  transcripts of this folder in the folder of the account used before, last written first:
  number, how long ago it was written, size, and the session id from the file name. It asks
  `Resume which session (1-N, Enter for 1)?`; a wrong answer is refused and asked again.
  - Only file names, modification times and sizes are read, never a transcript's content:
    no first prompt is shown, because that would mean reading what the user wrote.
  - It asks before switching. With no transcript (`session.no_transcript`), or without a
    terminal, the account in use stays.
  - `--pick` without `--continue` is a usage error, and so is `--pick` with no terminal to
    ask in (or with `--quiet`).
- **`sqd help --json`.** `sqd help [command] --json` prints the usual envelope with
  `data.command`: `{path, short, usage, group, aliases, examples, flags, commands}`.
  - `path` is the command as `"command"` gives it in every JSON envelope (`""` for the root).
  - `flags` holds the flags the command takes itself, `{name, shorthand, type, default,
    usage}`; the global flags are the root's.
  - `commands` nests every command `--help` lists, recursively; hidden commands stay out.
  - An unknown command is the usual `usage.invalid`.

## Consequences

- An agent can read one JSON document instead of parsing help screens. Its shape is a
  public contract like the other `--json` outputs.
- The list in `--pick` cannot say what each session was about. Its time and size usually
  tell sessions apart; reading content to say more is ruled out by the privacy rules.

## Rejected

- **Showing the first prompt of each session.** It reads transcript content.
- **A full-screen picker.** It needs a terminal UI library, a new dependency, for a list of
  at most 10 lines.

## Status

Accepted.
