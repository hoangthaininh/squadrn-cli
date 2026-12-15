# 0046. When an account hits its limit, and picking the least used account

## Context

A workspace's pool can hold several Claude accounts, and `sqd use` switches between them by
hand (ADR 0039). `sqd usage` shows the readings the status line records. Today nothing
happens when a session hits a rate limit. The user notices that the turn failed, opens
`sqd use`, compares the numbers and switches. With three accounts, picking by hand at every
start is also tedious.

Claude Code documents everything this needs, so no credential is read and no endpoint is
called:

- The `StopFailure` hook runs when a turn ends on an API error. Its `error` field is
  `rate_limit` for a rate limit (Hooks, "StopFailure input").
- A hook that does not run in the background can return `terminalSequence`. Claude Code
  writes an allowlisted escape sequence through its own terminal path: OSC 0/1/2 titles,
  OSC 9, OSC 99, OSC 777, or BEL. This works for `StopFailure` (Hooks, "Emit terminal
  notifications").
- The status line input carries `rate_limits.five_hour` and `rate_limits.seven_day`, with
  `used_percentage` and `resets_at` (Status line). squadrn already records them in
  `internal/usage`.

Orca solves the same problem by reading the account's OAuth token and calling
`api.anthropic.com/api/oauth/usage` and `reset_rate_limits`. squadrn never does that
(AGENTS.md, "Never").

## Decision

### 1. `notify-limit`, a new hook of squadrn-core

- It is registered for `StopFailure` with the matcher `rate_limit`, and not as `async`,
  since `terminalSequence` needs that. It runs only on that error, so it costs nothing on a
  normal turn.
- It finds the account from `CLAUDE_CONFIG_DIR` and the workspace from
  `SQUADRN_WORKSPACE`. It acts only on the approved snapshot of the profile (INV-11).
- It marks the account **limited** in the usage store:
  - until the latest reset of the windows at 100% in its latest reading, or with none at
    100% (the reading may be a little behind), the reset of the fullest window;
  - with no reading or no reset time, for at most 5 hours, a whole 5-hour window.
- A status line reading taken later, with other values and every window below 100%, ends
  the mark early: the account answered again. The same values again do not, since the
  status line shows the last answer again after the failure.
- It picks the next account of the pool with the rule of section 3, never the limited one.
- It returns a `terminalSequence`. The sequence is a desktop notification for the terminal
  in use:
  - OSC 9 for iTerm2, WezTerm and Windows Terminal;
  - OSC 777 for Ghostty and Warp;
  - OSC 99 for Kitty.
  The terminal is told by `TERM_PROGRAM`, or by `KITTY_WINDOW_ID` for Kitty. For any other
  terminal it falls back to BEL. The text is, for example:
  `acct-a hit its 5-hour limit until 17:40 · sqd use acct-b --continue`. The text lives in `msg`.
- It exits 0 in every case. A failure to mark the account is logged to stderr, which Claude
  Code ignores for this event, and never affects the session.
- `sqd use`, `sqd usage` and `sqd statusline` show a limited account as
  `limited until 17:40`, or `limited` when the end is not known. The `--json` outputs of
  `use` and `usage` gain `limited` and `limited_until`. The status line's suggestion skips
  a limited account.

The hook never switches the running session's account, which is fixed at start, and never
resumes a session by itself. The user runs the command the notification gives.

### 2. `pick`, a new key of a workspace

- `pick = "manual"` (the default) keeps today's behavior.
- With `pick = "least-used"`, the shim chooses among the workspace's pool each time it
  starts `claude`, with the rule of section 3.
- An account picked with `sqd use <account>` on this machine still wins, until
  `sqd use --reset`. With `least-used`, `--reset` goes back to automatic picking.
- `sqd which claude` adds a `picked` row that says why: `least used (12%)`, `by sqd use`,
  `no recent reading, first of the pool not limited`, `every account is limited, so the
  default`, or `default of the pool`; `--json` adds `picked_by`.
- The shim reads the readings of the pools that use the key, and the time, once when it
  loads the profile, so every decision of one run agrees; a profile without the key reads
  nothing more than before.
- INV-1 gains this third case. It stays deterministic: the same readings at the same time
  give the same account.
- The key applies to Claude only. Codex readings are not recorded, so a Codex pool keeps
  `manual`, and `profile.invalid` refuses `pick` on a workspace with only Codex.

### 3. The rule that ranks a pool

For each account of the pool, at `now`:

1. A limited account is left out. If every account is limited, use the default account; the
   session will say it is limited.
2. An account with a fresh reading (`Reading.Fresh`) has the score
   `max(5-hour used, 7-day used)`, where a reset window counts as 0%.
3. Accounts with a fresh reading below 90% come first, lowest score first. Then accounts
   with no fresh reading. Then fresh accounts at 90% or more, lowest first.
4. Ties go by the order of the pool in the profile.

The shim reads at most one small file per account of the pool. The latency benchmark must
stay within 20% of main.

## Consequences

- A user with several accounts keeps working after a limit with one command, and with
  `least-used` rarely hits a limit at all.
- `pick` changes the profile format. A squadrn older than this release refuses the key with
  `profile.invalid`, so a team turns it on only once every machine has the release. The
  schema and `docs/profile.md` say so.
- The usage store gains a field for the limited state. An old store file without it reads
  as not limited.
- Nothing reads a credential, opens a connection (INV-9) or stores a prompt (INV-6).

## Rejected

- **Reading usage from Anthropic's OAuth endpoint, or spending a rate-limit reset**, as Orca
  does. These are undocumented, they use the subscription token, and a reset is spent for
  the whole organization.
- **Switching the account of a running session.** Its configuration folder is fixed at
  start, and `/login` inside it would overwrite the account's sign-in (see the
  troubleshooting entry for `--continue`).
- **Resuming the session on the next account automatically.** It would start a session
  nobody asked for and copy the conversation to another organization without a choice.
- **A notification on every limit warning before the limit.** The status line already shows
  the readings; a notification belongs to the moment work stops.

## Status

Accepted. The hook was first named `limit-handoff`; it is `notify-limit`, to follow the
`<role>-<object>` names of the other hooks, with `notify` as a new role.
