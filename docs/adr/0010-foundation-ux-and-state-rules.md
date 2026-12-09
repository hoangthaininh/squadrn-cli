# 0010. Fill the gaps in the foundation's error catalog, prompts and directories

## Context

Building the foundation packages (`xdg`, `msg`, `ui`, `state`) exposed places where the spec
left behavior users and scripts can observe undefined:

- a damaged `manifest.json` or `journal.json` had no error code; `internal.unexpected` would
  wrongly call it a bug in squadrn;
- `plan.header` names an account, but some changes (shims) belong to no account;
- the intent journal says to keep and warn about a file the user changed mid-run, with no
  warning text;
- prompts were tied to stdout being a terminal, although the question goes to stderr and the
  answer comes from stdin;
- `SQUADRN_HOME` gathers the three directories under one root without naming them;
- the global flags table lists flags no command can use yet;
- the help layout (Examples before Flags, a Docs line) had no milestone;
- whether `--yes` answers a typed confirmation was not stated, while the error for a missing
  terminal tells the user to add `--yes`.

## Decision

1. New error code `state.invalid` (exit 1): `{file} is not valid squadrn state` /
   `squadrn could not read it, so nothing was changed.` / `sqd doctor`.
2. New messages: `plan.machine` (`Plan for this machine`), shown before changes with no
   account, and `apply.recovery_conflict` (`{path} changed during an interrupted run; left as
   is`). Help text, the `error:` label, the prompt choices and the usage details squadrn writes
   itself are catalog entries too.
3. A question is asked only when stdin and stderr are terminals. Color stays decided per
   stream, as specified.
4. `SQUADRN_HOME=<root>` means `<root>/config`, `<root>/data` and `<root>/state`. Like
   `XDG_*_HOME`, a relative value is ignored.
5. Global flags arrive with the first command that uses them. The foundation adds `--color`
   and `--no-color`, because it implements the color order; `--json`, `-q`, `-v`,
   `--dry-run` and `--yes` follow with `version --json` and `sync`.
6. Every `--help` uses the specified layout now, with its strings in the catalog.
7. `--yes` also answers a typed confirmation (`ConfirmTyped`, used by `account purge`), so the
   `Run: sqd {command} --yes` line of `usage.confirmation_required` always works and a purge
   can be scripted. Interactively, Enter or `y` is still not enough.

## Consequences

- `docs/spec.md` gains the new code and messages, the prompt rule, the `SQUADRN_HOME` layout
  and this ADR's row; the user troubleshooting guide needs a `state.invalid` entry.
- `sqd sync > plan.txt` can still ask for confirmation, while `sqd sync < /dev/null` fails with
  `usage.confirmation_required` instead of waiting for input.

## Status

Accepted, 2026-12-04, approved by the project owner during the foundation work.
