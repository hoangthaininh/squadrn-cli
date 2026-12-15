# 0047. Tracking sessions, and `sqd ps`

## Context

With several workspaces and accounts, a user often has three or more Claude Code sessions
open in tabs. Nothing shows which of them is working, which one waits for a permission
answer, and which one stopped on a limit. Orca shows this on a board, and learns the state
from hooks, with the undocumented OSC 7501 report as a fallback.

Claude Code documents the hooks this needs (Hooks):

- `SessionStart`, `UserPromptSubmit`, `Stop`, `StopFailure` and `SessionEnd`;
- `Notification`, with the types `permission_prompt`, `idle_prompt` and
  `elicitation_dialog`;
- `"async": true`, which runs a hook in the background without blocking the turn;
- the common input fields `session_id`, `transcript_path` and `cwd`.

## Decision

### The hook

- `track-session`, a new hook of squadrn-core, is registered for the six events and
  `PostToolUse`. It runs `async` on every event but `SessionEnd`, which runs in the
  foreground with a 5-second timeout: the session is exiting, and the docs do not say a
  background hook outlives it.
- It writes one file per session: `~/.local/state/squadrn/sessions/<session_id>.json`, with
  `WriteAtomic`. The file holds these fields:
  - `session_id`, `agent` (`claude`), `workspace`, `account`, `cwd` and `transcript_path`;
  - `state`;
  - `since`, when the state began, and `updated`.
- `state` is one of:
  - `idle` right after `SessionStart`;
  - `working`: after `UserPromptSubmit`, or `PostToolUse` while `waiting`, since a tool
    ran once the prompt was answered (`PostToolUse` changes nothing else, and only
    refreshes `updated` once a minute);
  - `waiting`: after `Notification` `permission_prompt`, `elicitation_dialog` or
    `elicitation_url_dialog`. Claude Code sends these after about six seconds without
    typing in that session (Hooks reference, "Notification"), so a session in another tab
    shows `waiting` six seconds late. `PermissionRequest` fires at once, but also when
    nobody is asked, as in auto mode, so it is not used;
  - `idle`: after `Stop`, or `Notification` `idle_prompt`;
  - `limited`: after `StopFailure` `rate_limit`;
  - `failed`: after any other `StopFailure`;
  - `ended`: after `SessionEnd`.
- It stores no prompt, no message and no tool input (INV-6, and privacy).
- Input is untrusted (spec, "Đầu vào đối kháng"). A `session_id` that is not a UUID is
  ignored, so the file name cannot leave the folder. Paths are stored as given and only
  displayed.
- It always exits 0 and never writes to stdout, so it can never change a session.

### `sqd ps`

```
sqd ps [--all] [--json]
```

- It lists sessions that are not `ended`, newest first, with the columns WORKSPACE,
  ACCOUNT, FOLDER, STATE and SINCE. Folders use `~`.
- A `limited` row adds the command of ADR 0046: `limited, run: sqd use acct-b --continue`.
- `--all` adds sessions that ended in the last 24 hours.
- A session that is not `ended`, with no hook event and no change to its transcript for 6
  hours, shows as `stale`: it probably exited without `SessionEnd`.
- `--json` prints `{"sessions": [...]}`, one object per session with the stored fields plus
  `stale`; its shape is in the spec's table of JSON outputs, like the others.
- The exit code is 0, also when no session is listed.

### Upkeep

- `sqd sync` deletes the files of sessions that are `ended` or `stale` and older than 7
  days.
- `sqd self uninstall` removes the folder (INV-5).
- `sqd doctor` adds nothing: a missing folder only means no session has run yet.

## Consequences

- Every session runs one more short process per prompt and per stop. It runs in the
  background, so the turn does not wait for it.
- Codex is not tracked yet. Its hooks are a separate format, and a later change can add
  them under the same file shape with `agent = "codex"`.
- The state is as good as the hooks: a session killed with `kill -9` shows as `stale` after
  6 hours, not at once.

## Rejected

- **Parsing OSC 7501 or the terminal title**, as Orca does. OSC 7501 is in Claude Code's
  changelog only, and titles are not an interface. squadrn also never sits between the
  terminal and the agent.
- **Reading transcripts to show the last message.** The transcript format is not documented,
  and it would put conversation text on the screen of `sqd ps`.
- **A live, full-screen view.** `watch -n 2 sqd ps` already gives that in a terminal.

## Status

Accepted. The implementation added `PostToolUse` to leave `waiting`, runs `SessionEnd`
in the foreground, and starts a session `idle`; the text above says so.
