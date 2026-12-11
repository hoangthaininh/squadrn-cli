# 0039. Flexible account use: usage readings, account pools, user-triggered switching

## Context

A user may own several Claude Team or Codex accounts and want to move work between them, for
example when one account nears its 5-hour limit. The spec listed this as a non-goal ("Không
tự xoay account hay gộp hạn mức để né giới hạn sử dụng…"): squadrn bound each workspace to one
account, the only way to change it was to edit the profile, and squadrn could not show how
much of an account's limits was used.

Claude Code already hands that figure to the status line command: the session JSON on stdin
holds `rate_limits.five_hour` and `rate_limits.seven_day`, each with `used_percentage` (0 to
100) and `resets_at` (Unix epoch seconds) ([Customize your status line](https://code.claude.com/docs/en/statusline.md),
"Available data" and "Rate limit usage"). It comes only for claude.ai subscribers, only after
the session's first API response, each window may be absent on its own, and Claude Code drops
a window once its `resets_at` passes. squadrn already ships `sqd statusline`, which read this
input and dropped it. Codex has no such feed.

## Decision

1. **Non-goal replaced.** The spec's line is replaced by: switching stays user-triggered, with
   no automatic rotation; squadrn shows usage and suggests, the user decides; the terms of each
   provider are the user's responsibility.
2. **Usage readings (first change).**
   - `sqd statusline` parses its input, bounded at 1 MiB, and keeps printing
     `{workspace} ({account})` alone when there are no rate limits, the input is not JSON or
     is larger than the bound. With them it appends each window present, for example
     `acme (acme-claude) · 5h 87% ↻14:30 · 7d 41%`: percentages rounded down, the 5-hour reset
     in local time. A window at or above `usage_warn` is marked `⚠` and, when color is
     allowed, yellow. stdout is a pipe to Claude Code, which draws ANSI colors in its own
     terminal, so color follows `--color`, `CLICOLOR_FORCE`, `NO_COLOR` and `TERM=dumb` as for
     a terminal; the mark does not depend on color. It still always exits 0.
   - The status line's separator, warning mark and reset arrow are the only non-ASCII text in
     the catalog (kind `kindStatus`): the line is drawn by Claude Code's interface and never
     pasted into a log, which is what the ASCII rule protects.
   - The reading is stored per account in `<state>/usage/<account>.json` (file 0600, folder
     0700, atomic write), for the account `CLAUDE_CONFIG_DIR` names, as the status line
     already finds it; no account, no reading. The file is rewritten only when a value changed
     or the stored one is a minute old, since Claude Code runs the status line after every
     message. A window whose `resets_at` has passed counts as 0% (reset); a reading older than
     five hours is stale.
   - `sqd usage [--json]` lists every account of the approved profile with its 5-hour and
     7-day use, the 5-hour reset and when it was observed; Codex accounts and accounts never
     observed show no reading.
   - `sync` offers each Claude account `"statusLine": {"type": "command", "command": "<squadrn>
     statusline"}`, `<squadrn>` being the stable absolute path also used for `processWrapper`,
     quoted for the shell like `apiKeyHelper` since Claude Code runs it through a shell. The
     key is only offered (`state.Change.Preserve` on a JSON key): written when the file lacks
     it, updated while it holds squadrn's value, and left without a notice when the user set,
     changed or removed it. It is recorded per key in the manifest, so `self uninstall`
     removes only what sync added; `self uninstall` already removes the state folder and with
     it the readings. `doctor` prints an `info` line for an account whose statusLine is the
     user's own, since its readings are then not recorded; `sqd statusline` or
     `squadrn statusline` by name, as the README told users to add it before, counts as
     squadrn's, records readings, and is left as it is.
   - `config.toml` gains `usage_warn`, a whole number from 1 to 100, default 85; another
     value is `config.invalid`.
3. **Account pools (second change).** A workspace's `claude` and `codex` accept a list, a pool
   whose first account is the default. The account in use is chosen per machine, kept in the
   state folder, with `sqd use <account> [--continue] [--reset]`. INV-10 becomes "the session's
   account is in the workspace's pool". `--continue` resumes the last session of the folder
   under the new account with `claude --resume <absolute transcript path>`
   ([Manage sessions](https://code.claude.com/docs/en/sessions.md), "Resume a session" and
   "Where transcripts are stored"). The status line suggests the pool account with the lowest
   fresh 5-hour use once the current one is at or above `usage_warn`.
4. **Still never.** Reading credentials, polling usage endpoints with an account's token,
   telemetry, or switching accounts without the user asking.

## Consequences

- A reading is only as fresh as the account's last session: an account used elsewhere, or not
  used for hours, shows an old or stale figure, and `sqd usage` says when it was observed.
- The first turn after a switch has no prompt cache, so it costs more of the new account's
  limit.
- Codex has no status line feed, so Codex accounts have no readings.
- Claude Code sends `rate_limits` only to claude.ai Pro, Max and Ultra subscribers, or behind a
  Claude apps gateway with a spend limit (statusline, "Rate limit usage"). Team is not listed,
  but a Team session on Claude Code 2.1.345 did send `five_hour` and `seven_day`, checked on a
  real machine; Enterprise is unchecked. An account that gets none keeps the pool and
  `sqd use`, without figures or a suggestion.
- On `--continue`, Claude Code itself sees that the transcript belongs to another account and
  asks: exit, change login, or copy the session to the signed-in account and continue. Copying
  warns that the new account's organization admins may be able to read the history; the
  original stays with the first account. sqd does not answer that prompt for the user.
- The first session of each account shows Claude Code's own first-run screens (theme,
  security notes, folder trust) once; sqd does not pre-seed them.
- A user who keeps their own statusLine gets no readings for that account unless their script
  pipes its input to `sqd statusline`.
- New strings: `statusline.separator`, `statusline.five_hour`, `statusline.seven_day`,
  `statusline.window`, `statusline.window_reset`, `statusline.warn`, `usage.*`,
  `field.account_column`, `field.five_hour`, `field.seven_day`, `field.resets`,
  `field.observed`, `config.problem.percent`, `doctor.statusline.other`, `help.usage.*`. No new
  error code. New package `internal/usage`, new command `sqd usage`.

## Status

Accepted. Decision 2 is implemented with this ADR; decision 3 is implemented in the change
that adds `sqd use`, with these facts:

- The pick lives in `<state>/selected.json` and counts only while the approved pool still
  lists the account; otherwise the default runs and `doctor` warns `workspace.selection_stale`.
  `Machine.Account` is the one place that applies it.
- `--continue` is Claude only. The Codex CLI reference ("codex resume") resumes a session by
  id, name, `--last` or the picker, from the account's own folder, and gives no way to resume
  a session of another `CODEX_HOME` by path, so Codex returns `session.resume_unsupported`.
  A Claude transcript whose project folder name would pass 200 characters is cut and hashed
  in a way the docs do not specify, so it is reported as `session.no_transcript`.
- The workspace layer of Claude settings is still generated from the pool's default account,
  so the tier model follows the default account's plan after a switch.
- The status line suggestion names the account of the session workspace's Claude pool with
  the lowest 5-hour use among readings that are fresh or whose 5-hour window has reset; no
  such reading, no suggestion. `sqd use` shows the stored 5-hour and 7-day readings.
