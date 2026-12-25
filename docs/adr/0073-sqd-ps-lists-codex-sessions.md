# 0073. sqd ps lists Codex sessions

## Context

`sqd ps` shows what each Claude Code session is doing, from the events of the `track-session` hook. ADR 0047
left Codex for later, since its hooks were another format. They now carry the same fields (`session_id`, a UUID;
`transcript_path`; `cwd`; `hook_event_name`), and ADR 0072 puts hooks into Codex accounts.

## Decision

- **sync adds `track-codex-session`** to each Codex account's `hooks.json` for seven events, with the
  same record and the same rule as Claude's: no prompt, message or tool input is stored, it prints nothing
  and always exits 0. `sqd ps`, `--all`, `--json` and the upkeep are unchanged; `agent` is `codex` in the JSON.

  | Codex event | State |
  | --- | --- |
  | `SessionStart`, except `compact` | `idle` |
  | `UserPromptSubmit` | `working` |
  | `PermissionRequest` | `waiting` |
  | `PostToolUse` while `waiting` | `working` |
  | `Stop`, `Interrupt` | `idle` |
  | `SessionEnd` | `ended` |

- **`PermissionRequest` is used here** though ADR 0047 refused it for Claude Code: Codex sends it when it is about
  to ask, and has no `Notification`. An answer given by another hook or by Codex's own review shows as `waiting`
  until the tool has run.
- **`PostToolUse` never takes a Codex session from `idle` to `working`,** as it does for Claude Code: its input does
  not say when the tool ran in a subagent.
- **It runs in the background,** except for `SessionEnd`, which Codex always waits for. Codex starts the user's
  login shell for each hook, which a turn should not wait for.
- **It has its own name.** Codex started inside a Claude Code session inherits `CLAUDE_CONFIG_DIR` too, so
  the environment does not say which agent asks.
- It ships in the same release as `guard-bash` for Codex, so the user reviews squadrn's hooks once.

## Consequences

- A session shows from its first prompt: when tried, Codex sent `SessionStart` only then.
- There is no `limited` or `failed`: Codex has no event that says a turn stopped on a limit, so there is no
  notification and no `run: sqd use …` for Codex either.
- Tried with codex-cli 0.171.0 and 0.180.0 and a model on this machine: a prompt, a request for approval, a
  long command, an interrupt and the end each show as in the table.

## Rejected

- **A column for the agent.** The account's name tells, and the table is as wide as it should be.
- **Reading Codex's transcripts.** Its docs say the format may change at any time.
- **`PostModelRequest` for limits.** It has an error message in words, and no type.

## Status

Accepted. Adds to ADR 0047.
