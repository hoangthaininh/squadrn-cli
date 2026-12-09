# 0014. Align with the Claude Code and Codex docs, and finish the output contract

## Context

A review of the foundation (`msg`, `ui`, `state`, `xdg`, `cli`) and of the profile rules
against the current Claude Code and Codex docs found points where the spec was outdated or
left an observable behavior open. Every point below changes something a user or a script
can see. The owner delegated the choices to the implementer on 2026-12-05; each one follows
the docs or the safer reading.

## Decision

1. **`ultra` plan.** `plan` of a Claude account accepts `ultra`, which Model configuration
   lists with Pro, Max, Team and Enterprise. Each plan still needs its `tier.claude.<plan>`.
2. **No `max` effort.** `agent.effort` is `low`, `medium`, `high` or `xhigh`. Model
   configuration says "`max` isn't accepted as a level in either key".
3. **Model values follow the docs.**
   - Tier values (`tier.claude.*`) are `haiku`, `sonnet`, `opus`, `fable` or a full name,
     without `[1m]`: a subagent's `model` accepts only those and `inherit` (Subagents), so
     `best` is refused there. The spec sample's `deep = "best"` becomes `"opus"`.
   - `agent.model` takes the tier values plus `best`, `opusplan` and `default`; `[1m]` only
     after `sonnet`, `opus`, `opusplan` or a full name, as the alias table lists.
   - `agent.advisor` takes `fable`, `opus`, `sonnet` or a full name (Advisor,
     `advisorModel`), with its own sentence `profile.problem.advisor_model`.
4. **Allow rules Claude Code ignores or reads differently are refused**, each with its own
   sentence:
   - a rule that names the tool's main field (`Bash(command:...)`, `Read(file_path:...)`,
     `Edit`/`Write(file_path:...)`, `Grep`/`Glob(path:...)`, `NotebookEdit(notebook_path:...)`,
     `WebFetch(url:...)`), which Permissions says is ignored
     (`profile.problem.field_rule`);
   - a `Read`, `Edit` or `Cd` pattern starting with a single `/`, which in a `--settings`
     file anchors at that file's folder, squadrn's own, not the project
     (`profile.problem.anchored_rule`). `./`, `//` and `~/` patterns are accepted.
5. **`state.symlink`** (exit 1): `Apply` refuses to change a file that is a symbolic link
   instead of reporting `internal.unexpected`. Reason: "squadrn does not change linked files
   yet, so it changed nothing."
6. **I/O failures of streams are `state.io_failed`**: a failed read of standard input while
   asking, and a failed write of stdout or stderr, including the JSON envelope and `--help`,
   which before exited 0 or as an internal error. The Printer keeps the first failed write
   (`Err`) and the command exits 1. New strings `io.stdin`, `io.stderr`.
7. **JSON `hint` and `note`.** `hint` is only a command a script may run, empty when none
   fixes the problem; `note` is the prose after it or the sentence that replaces it. Before,
   `hint` mixed both. A code missing from the catalog is reported as `internal.unexpected`,
   the code its message already uses.
8. **Help.**
   - A mistyped command can be suggested `help` (cobra skips it).
   - The Docs line links the README root until the docs have a section per command (the user
     docs work); the `#command` anchors pointed nowhere.
   - The program name at the start of the Usage line is cyan, the spec's "product name in
     `--help`".
   - Cobra's hidden `__complete` and `__completeNoDesc` commands are unknown commands until
     the milestone that adds `sqd completion`.
9. **The shim unsets `CODEX_API_KEY` and `CODEX_ACCESS_TOKEN`** for every Codex account.
   Codex reads a key and an access token from them (Environment variables); a stray value
   would override the account's login in `CODEX_HOME`.
10. **Printer primitives** for the next milestones: `Warn` (label `warning:`), `Next`,
    `Verbose`, `Table`, `Path`, `Progress`, `Help`, `Brand`, `Err`; plus `msg.Known` and
    `msg.IOError` (moved from `state`, so `ui` reports stream failures without importing
    `state`).

## Consequences

- Profiles with `effort = "max"`, `best` in a tier table, `haiku[1m]`, an advisor outside
  the list, a main-field rule or a `/path` rule now fail to load, with one sentence each.
  These values never worked as written in Claude Code, so no working setup breaks.
- Scripts reading JSON must read `note` for the prose; `hint` is safe to run.
- Domains with a port stay refused, stricter than Claude Code; a later ADR can relax it.
- Spec sections updated: data model (`Plan`), the profile sample, the rule list, model
  defaults, the shim unset list, the JSON contract, the msg and ui contracts, the error
  code table, the extra strings list, the help paragraph and the color table.
