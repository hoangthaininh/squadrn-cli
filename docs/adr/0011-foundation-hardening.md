# 0011. Harden the foundation's output, usage errors and prompts

## Context

A review of the foundation found behavior users and scripts can observe that was unsafe,
inconsistent or left open:

- values in messages (arguments, and later account names, paths and secret references from
  profiles pulled from remotes) were printed raw: a newline forged a second `error:` block and
  escape sequences could clear the screen or retitle the terminal window;
- flag errors passed the flag library's own English text through as `{detail}`, so the text
  could change with a dependency bump, and every usage error without a suggestion said
  `Check the flags for this command.`, even for an unknown command or an extra argument;
- `--quiet` hides the plan, yet a prompt could still ask to apply it;
- `--no-color` always beat `--color`, whatever their order;
- an empty or relative `HOME` made every squadrn directory relative to the current
  directory, which may be a user's repository;
- `Cancelled; nothing was changed.` was printed even if the process had already written files;
- paths are compared without Unicode normalization on macOS.

## Decision

1. `msg` escapes every placeholder value: C0 and C1 controls, DEL, invalid UTF-8 and the
   bidirectional override and isolate characters print as `\n`, `\x1b`, `\u202e` and so on.
   The printer escapes check areas, messages, plan paths and JSON keys the same way.
2. Usage errors keep the public code `usage.invalid` and take their first line from the
   catalog: `unknown command "{name}"`, `unexpected argument "{name}"` (a command without
   subcommands, or anything after `--`), `unknown flag {flag}`, `flag {flag} needs a value`,
   `invalid value "{value}" for {flag}`, `bad flag syntax {flag}`. The reason line fits the
   error: `Check the list of commands in the help.`, `Check the arguments this command takes.`,
   the valid values (`Use auto, always or never.`), or the default for flags. A suggestion is
   shown only when it differs from the argument and the argument is not empty.
3. `usage.confirmation_required` reads `confirmation needed but {reason}`, where the reason is
   `no terminal is attached`, `--json never asks` or `--quiet hides what would change`.
   `--quiet` without `--yes` never asks.
4. `--color` and `--no-color` set one value, so the last one given wins.
5. New error code `state.no_home` (exit 1): `the HOME variable is not an absolute path` /
   `squadrn keeps its files under your home directory and will not guess another place.` /
   *Set HOME to your home directory, then run the command again.* `xdg.Home` returns it;
   `Expand` and `Abbreviate` leave paths unchanged for an unusable home, and a home of `/`
   abbreviates nothing.
6. `Cancelled; nothing was changed.` is printed only when the process has not written a file;
   otherwise a cancelled command just exits 130.
7. Unicode normalization of paths is not added: it would need `golang.org/x/text`. It is a
   known limit, with case folding by `strings.ToLower` and case-sensitive APFS volumes.

## Consequences

- The spec's catalog tables, prompt rules, adversarial input section, global flags table,
  dependency table and code contract change accordingly.
- `internal/cli` imports `github.com/spf13/pflag` directly for the flag value types and the
  typed flag errors; it was already linked through cobra.
- The `Run:` line colors only the command; prose after it, such as `after reading the squadrn
  release notes`, stays plain, so what looks runnable can be copied and run.
- JSON output carries the same escaped values in `message` and `hint`: a consumer that
  prints them to a terminal stays safe, and a hint for a path holding control characters was
  not runnable unquoted anyway.
- A workspace written as `Café` in NFC does not match a directory spelled in NFD; the
  user troubleshooting guide should say so.

## Status

Accepted, 2026-12-04, approved by the project owner after the foundation review.
