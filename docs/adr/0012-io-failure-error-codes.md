# 0012. Report file system failures with their own error codes

## Context

A failed read, write, delete, directory creation or lock (permission denied, a full disk, a
closed standard output) reached the user as `internal.unexpected`, which says `This is a bug
in squadrn.` and asks for a bug report. The same happened when `Apply` found a file saved
after the plan was made. Neither is a bug, and each needs a different next step.

## Decision

1. New error code `state.io_failed` (exit 1): `could not {action} {path}: {reason}` /
   `squadrn stopped there and recorded any changes it had already made.` / *Fix the cause above,
   then run the command again.* `{action}` is one of the catalog verbs `read`, `write`,
   `delete`, `create`, `lock` and `change the permissions of`; `{reason}` is the system's own wording, such as
   `permission denied`; `{path}` is the file, or `standard output` for a command's result.
2. New error code `state.file_changed` (exit 1): `{path} changed while squadrn was applying
   the plan` / `It was saved after the plan was made, so squadrn left it as it is.` / *Run the
   command again to plan from the current content.*
3. `state.IOError` turns a system error into `state.io_failed`, keeping an error that already
   has a code. Every file operation in `state` and the result writes of `version` and
   `--help` go through it; the Printer's writes still ignore errors and follow when the
   Printer gains its next primitives.
5. A journal that `Apply` finds without `Recover` having run stays `internal.unexpected`:
   every write command must call `Recover` first, so reaching it is a bug in squadrn.
6. `internal.unexpected` stays for real bugs, such as a plan that breaks `Apply`'s rules.

## Consequences

- The spec's catalog tables, the extra catalog strings, the code contract and the intent
  journal section name the new codes; the user troubleshooting guide needs an entry for each.
- `{reason}` comes from the operating system in English, like the rest of the CLI.
- When Recover reports several failures, the first one is shown; the journal is removed, so
  the others are not shown again. The reason line does not claim that anything changed, so
  it also fits a failed read or a closed standard output.

## Status

Accepted, 2026-12-04, approved by the project owner.
