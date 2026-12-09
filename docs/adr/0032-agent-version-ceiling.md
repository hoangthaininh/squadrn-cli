# 0032. Accept newer agent releases up to a ceiling

## Context

`internal/compat/agents.toml` pinned `max_version` to the newest release checked on a real
machine (Claude Code 2.1.337, Codex 0.174.0), and every version past it was untested.
Claude Code updates itself several times a week, so right after a fresh install
`sqd sync` stopped with `agent.version_untested` (exit 1) until `--force`, and
`sqd doctor` warned and exited 3, which breaks a CI job that runs it.

The same check also failed older and unreadable versions with the same message: an
unreadable version printed "claude unknown is outside the tested range", and an old agent
was told to pass `--force` when the fix is to update it.

## Decision

- Each agent in `agents.toml` gets `ceiling`, the first release squadrn does not accept
  without `--force`. It is explicit data, not derived, so `sqd version`, the release notes
  and the code read one value. A test keeps it above `max_version`, on a minor boundary
  (`x.y.0`) and no further than the rule:
  - from 1.0 on, at most the next minor: Claude Code 2.1.x gets `2.2.0`. Patch releases are
    the auto-updates; a minor release is where Claude Code changes settings or flags.
  - for 0.x, at most five minors past `max_version`: Codex 0.174.x gets `0.179.0`. Codex
    0.x gives almost every release a new minor number, so "next minor" would fail on the
    first update, the same false alarm as before. Five minors cover several weeks of
    releases, enough to reach the next squadrn release; a larger jump still stops. The weekly
    docscheck `-commands` run flags new subcommands in between.
- `compat.Agent.Fit` places a version in one of five classes and replaces `Tested`:
  - tested, `min_version` to `max_version`: doctor `ok`, sync goes on.
  - accepted, past `max_version` and below `ceiling`: doctor prints an `info` line
    (`doctor.version_accepted`) and exits 0; sync goes on without a line, so its text and
    JSON output do not change.
  - older than `min_version`: new code `agent.version_unsupported`, hint `{agent} update`
    (`claude update`; `codex update` is in the subcommands listed by `codex --help`, and the
    Codex CLI docs, "Update Codex", also give the install script).
  - `ceiling` or newer: `agent.version_untested`, whose message now names the ceiling.
  - unreadable: new code `agent.version_unreadable`, "could not read the claude version",
    hint `{agent} --version`.
  Sync stops for the last three and doctor warns (exit 3). `--force` still skips all three,
  since that is what the flag says; its help now reads "Allow an agent version squadrn does
  not accept".
- A pre-release or build suffix (`2.1.340-beta.1`) counts as the release it leads to, but is
  never tested: below the ceiling it is accepted, `2.2.0-beta.1` is past it, and a
  pre-release of `min_version` is older.
- `sqd version` prints a third line, "Accepts Claude Code below 2.2.0 and Codex below
  0.179.0", and `--json` adds `ceiling` next to `min` and `max`. The release notes list
  "Claude Code 2.1.293 to 2.1.337, accepted below 2.2.0".

## Consequences

- A fresh install with a self-updated agent syncs, and `sqd doctor` exits 0 in CI.
- Output a script can see changes: two new error codes, a new message for
  `agent.version_untested`, an `info` line in doctor, a third `sqd version` line and a new
  JSON key. The JSON change only adds a key; the codes are new, so a script matching
  `agent.version_untested` for an old or unreadable agent must also match the new ones.
- A minor release of Claude Code within a squadrn release's life now stops sync again, by
  design. Raising `max_version` means raising `ceiling` with it; the test fails until both
  agree with the rule.
- squadrn now runs, unwarned, on agent releases nobody checked. The ceiling bounds how far,
  and doctor's `info` line still shows the version is past the tested range.
