# 0038. Command-line UX, round two: runnable hints, completion, sharper doctor

## Context

A review of the command line after ADR-0031 found hints that could not be pasted as they
were (`Run: sqd sync --force after reading the squadrn release notes`), suggestions whose
`Run:` line was the help page rather than the corrected command, a doctor that printed a
problem without its code and repeated the same fix, the same `workspace.not_synced` once per
missing file, and no shell completion although cobra provides it. Declining a confirmation
exited 0 or 130, so a script could not tell "no" from success or from Ctrl+C. `config.toml`
accepted `[ui].color` and `[log].level` and read neither.

## Decision

- **A `Run:` line is a bare command** that runs as it is; the prose that followed some
  commands moves into the why line (`agent.version_untested`, `profile.diverged`,
  `internal.unexpected`, `profile.not_approved`). A style test refuses a note next to a
  command.
- **Corrected commands.** After `Did you mean X?`, `Run:` is the command line the user typed
  with X in place of the mistake. Unknown flags get the nearest long flag. An unknown account
  or workspace with no near name points at `sqd account list` or `sqd workspace list`.
- **`sqd completion bash|zsh|fish`** prints cobra's script; the hidden `__complete` command
  answers it. The rejection of `__complete` from ADR-0014 is lifted.
- **Doctor.** Under each `fail` or `warn` line, an indented line holds the code and its
  `Run:` command (or note). The summary ends with those commands, each once, failures first:
  `Next:` for one, a numbered `Next steps:` list for several (also used by `init`).
  `workspace.not_synced` is reported once per workspace at the most severe level. Two new
  warnings, exit 3: `workspace.dir_missing` (the workspace folder is not on this machine, `Run:
  mkdir -p <dir>`) and `workspace.gate_missing` (the first word of `gate.command` is not on
  `PATH`; shell syntax, builtins and relative paths are not checked).
- **`profile.not_approved`** reads `checked-out commit <head> is not the one you approved
  (<trusted>)`, with 7-character hashes as in `sqd profile status` and the `Committed`
  line of `--commit` (ADR-0037). `profile.not_a_repo` follows the bare-command rule too, and
  the next steps after `account add` or `workspace add` without `--commit` (commit, approve,
  then the next command) print as one numbered list.
- **Declining exits 1.** No, Ctrl+D or end of input at a question prints `Cancelled; nothing
  was changed.` when nothing was written, and exits 1. 130 stays for Ctrl+C.
- **`sync` ends with the next step:** `sqd account login <name>` for each account in use that
  signs in interactively and is signed out, else `sqd doctor`. Its JSON `data` gains
  `dry_run`.
- **`agent.exec_failed`** (exit 1) reports an agent the system cannot run while squadrn only
  reads its version or sign-in; `Run: <agent> --version` shows the same error without squadrn.
- **Smaller changes.** `run` usage is `run <agent> [flags] [-- args...]`. `env --json` with
  `--format sh` or `fish` is a usage error. `which` keeps the reason code for JSON only and, in
  a workspace that does not allow the agent, prints the two ways to fix it. Paths under home
  print as `~` in `workspace add --dir` and `run` errors. `init` without a terminal names the
  startup file, and for fish prints the `fish_add_path` line for `config.fish`. `account
  logout` confirms with `<name> is signed out.`
- **`config.toml`** no longer accepts `[ui]` or `[log]`; the reason says the key is no longer
  read and, for color, to use `--color` or `NO_COLOR`.

## Consequences

- Every hint can be copied; the troubleshooting samples, the spec message table and the
  goldens change with the wording.
- Scripts that treated a declined confirmation as success see exit 1.
- A `config.toml` with `[ui]` or `[log]` stops every command, the shim included, until the
  table is deleted; the message says exactly that.
- `sync` runs the sign-in status of the accounts in use after it applies, bounded by the
  doctor timeout per account; JSON and `--quiet` skip it.
- The doctor fix line separates the code from the command with two spaces, ASCII only.

## Status

Accepted.
