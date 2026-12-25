# 0072. guard-bash in Codex, once the user has reviewed it

## Context

`guard-bash` stops destructive commands in Claude Code sessions. Codex sessions of the same accounts had
nothing like it. Codex now has hooks of nearly the same shape (Codex docs, Hooks): `PreToolUse` with the
matcher `Bash` gets the command in `tool_input.command`, and exit code 2 blocks it with the reason on stderr.
Tried with codex-cli 0.171.0 and 0.180.0, the ends of the tested range, and a model on this machine: the hook
as it is blocks `git push --force`, and nothing else changes.

Two things differ from Claude Code:

- **Codex skips a hook until the user has reviewed its exact definition** in `/hooks`, and again after it changes
  (Hooks, "Review and trust hooks").
- **It runs the command in the user's login shell,** not in `sh`.

## Decision

- **sync adds `guard-bash` to `hooks.json` in each Codex account's folder,** as one element of the event's list.
  Hooks the user keeps in that file stay, and uninstall takes out only squadrn's.
- **squadrn never reviews a hook for the user.** It could write the record Codex checks; that would defeat what
  Codex asks for. Nor does it use `--dangerously-bypass-hook-trust`.
- **It says what is left to do:** sync, when it writes the file, and `sqd doctor`, as an `info` line, so a
  machine with nobody to review a hook, such as CI, still exits 0.
- **The definition stays the same between versions,** since a change asks every user to review again. A test holds
  its text. It names the stable path of the binary, as Claude's hooks do.
- **The command uses only what every login shell has,** fish included. When squadrn is gone it blocks with a
  reason, as in Claude Code (ADR 0017).
- `doctor` reads the reviews from `[hooks.state]` in the account's `config.toml`.

## Consequences

- Until the review, Codex runs as before. `codex exec` does not mention skipped hooks at all.
- `[hooks.state]` is not in Codex's docs. If it changes, doctor's line is wrong and nothing else. doctor does not
  see that a hook was changed after its review; Codex does, and asks.
- Asking Codex itself (`codex app-server`, `hooks/list`) would be exact, but it opens connections and writes to
  the account's folder, which doctor must not do (INV-9).
- `guard-bash` is a net against mistakes, not a boundary, there as here; Codex's docs say the same of hooks.
- Codex users review once after this update, and again if a later version adds hooks: hooks planned
  together are released together.

## Rejected

- **A Codex plugin with the hooks.** It needs the same review, and an install step on top.
- **`[hooks]` in `config.toml`.** Codex warns when a folder has both forms, and people use `hooks.json`.
- **`doctor` as a warning.** Exit 3 on every CI machine, for something only a person can do.
- **Codex's own `rules`.** They are experimental, match prefixes only, and decide what leaves the sandbox.

## Status

Accepted.
