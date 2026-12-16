# 0053. Resume on another account as a fork

## Context

`sqd use <account> --continue` (ADR 0039, ADR 0049) switched the workspace's account, then ran
`claude --resume <transcript>` on the new account, with the newest transcript of the folder
from the old account's folder. A user reported that the session did not carry over. Tried
against Claude Code 2.1.347 with a copy of a real transcript, under the second account's
`CLAUDE_CONFIG_DIR`:

- `claude -p --resume <path>` stops: "This session was started with another account […] To
  continue on the current sign-in, add --allow-account-switch (same session) or
  --fork-session (a copy)." In a terminal the same check is the "This session belongs to
  another account" dialog. The docs do not describe it, so the guides asked users to pick
  **Copy to … and continue** and never **Change login**.
- With `--allow-account-switch` the session keeps its id and Claude Code **writes on into the
  file in the old account's folder**. Nothing appears in the new account's `projects/`, so
  `/resume` and `claude --continue` on the new account never see the conversation.
- With `--fork-session` the old file is untouched, and a new session with the whole history
  appears in the new account's `projects/<folder>/`.

Claude Code docs, Sessions, "Branch a session": "From the command line, combine `--continue`
or `--resume` with `--fork-session`." The same section says that sessions created this way
"get their own session IDs". CLI reference, `--fork-session`: "When resuming, create a new
session ID instead of reusing the original".

## Decision

`sqd use <account> --continue` (with or without `--pick`) runs
`claude --resume <transcript> --fork-session` on the new account. The output is unchanged:
`Resuming <path>.` and then Claude Code.

- The conversation continues as a copy with a new session id in the folder of the account
  now in use. The original stays, as it was, in the old account's folder.
- Claude Code no longer asks whose session it is, so the **Change login** choice, which signs
  the new account's folder in again, is no longer on the way.
- `sqd use` still reads no transcript content, and squadrn writes no transcript itself:
  Claude Code makes the copy.

## Consequences

- After the switch, the conversation belongs to the new account: `/resume`,
  `claude --continue` and the next `sqd use … --continue` find it there.
- Following the docs on forks, grants of "Allow for this session" are asked for again, and a
  plan mode session does not come back in plan mode.
- The copy shares the history, including files Claude read, with the new account's
  organization, as **Copy to … and continue** did.
- A `claude --resume` run by hand on another account's session still shows the dialog. The
  troubleshooting guide keeps the advice for that case.
- docscheck tracks "Branch a session" (`claude.fork-session`).

## Rejected

- **`--allow-account-switch`.** It keeps the id, but it writes into the old account's folder,
  which is the reported bug, and the docs give it for `claude -p` only.
- **Copying the transcript into the new account's folder, then `--resume <id>`.** squadrn
  would write session files and depend on their layout. Claude Code makes the same copy
  with `--fork-session`.
- **Keeping the dialog and the guide.** It is undocumented, a wrong choice signs the wrong
  account in, and the user who reported the bug ended up without the session.

## Status

Accepted.
