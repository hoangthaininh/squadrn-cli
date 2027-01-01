# 0082. Find the sessions of other accounts

## Context

`cross_session = true` lets the sessions of a workspace message each other. A workspace may have a pool of accounts, and
somebody who opens one session on each expects one of them to hand work to the others. Tried with Claude Code 2.1.352 on
Linux, on 2026-12-31, by name with sessions of six accounts and by address with four, without a terminal (`claude -p`):

| Sessions | By name | By address |
| --- | --- | --- |
| Same account | Listed by `ListAgents`; message and reply arrive | Works |
| Different accounts | Not listed; `No agent named '…' is reachable` | Message and reply arrive |
| The receiver's workspace has no `cross_session` | Listed when the account is the same | Refused by the receiver |

The setting that `sqd sync` writes with `--settings` won over the `refuse` in the account's own settings, and a session
that got work this way gave it to a subagent of its own before it answered.

So the channel is there, and only the finding is missing: Claude Code lists the sessions of one configuration folder, and
squadrn gives each account its own. The address is `uds:` and the path of the session's inbox socket. A user finds it as
`Peer address` in `/status` (Cross-session messaging, "The session's inbox socket"), one terminal at a time, and it
changes at each start.

squadrn already has the place for it. `track-session` records every session of every account, and `sqd ps` lists them
(ADR 0047). Claude Code gives hooks the socket's path in `CLAUDE_CODE_MESSAGING_SOCKET` (Environment variables), and the
name set with `--name` or `/rename` as `session_title`, on `SessionStart` and `UserPromptSubmit` (Hooks reference).

## Decision

### `sqd ps`

- **A NAME column** comes first when a listed session has a name. `--json` gets `name`, null without one.
- **`sqd ps --peers`** lists the sessions that can be messaged from the current folder:

  ```text
  NAME     ACCOUNT    FOLDER         STATE    ADDRESS
  backend  acme-2     ~/work/acme    idle     uds:/run/user/1000/cc-socks/1240905.sock
  tests    acme-3     ~/work/acme    working  uds:/run/user/1000/cc-socks/1240907.sock
  ```

  These are the Claude Code sessions of the current folder's workspace, on any account, that have not ended, are not
  stale, and whose socket exists. The session that runs the command is left out. A session without a name shows `-`.
- **`--json` gets `address`,** null for every session that `--peers` would not list in its own workspace.
- **Without `cross_session` in the workspace** `--peers` prints one line that says so and names the key, and exits 0.
  Outside every workspace it is `workspace.not_found`. With no session to list it says so, and `Next:` is how to open one,
  with the workspace's first account: `sqd run claude --account acme-1 -- --name <name>`.
- `--peers` and `--all` together are a usage error: an ended session has no address.

### Claude knows about it

In a workspace with `cross_session`, and only there, sync adds two things to the workspace's settings file:

- **A `SessionStart` hook, `note-peers`, that tells Claude** that its other sessions may run on another account, where
  `ListAgents` and names do not find them; to run `sqd ps --peers` always, even when `ListAgents` says that none is
  running; and to pass ADDRESS as `to` in `SendMessage`. It reads nothing. The "even when" matters: `ListAgents` states
  that no other session is running, and with a note that only named the command Claude believed that and stopped.
- **The allow rule `Bash(sqd ps --peers)`,** so that the lookup asks nothing.

"Give the API to backend" then works whichever account backend is on, with nothing to copy.

### The record

- `track-session` also stores `name` and `address`, and refreshes both on `SessionStart` and `UserPromptSubmit`: the only
  events with the name. A rename therefore shows after the next prompt.
- **It never stores `CLAUDE_CODE_MESSAGING_TOKEN`,** nor reads it. A socket's path is no secret: its folder is open to the
  same user only, and the receiving session decides what it accepts.
- squadrn looks whether the socket exists and never connects to it. When two records name one socket, the newer has it.

## Consequences

- One request can be worked on by sessions of several accounts, each with subagents of its own. squadrn starts none of
  them and sends no message: that stays with Claude Code, and squadrn stays no orchestrator (spec, "Phi mục tiêu").
- **The workspace is the limit of what squadrn shows, not of what can arrive.** `accept` takes messages from any session of
  the same user on the machine. `docs/profile.md` says so next to the key.
- A message carries no permission: each session still asks in its own terminal. Two sessions can go on answering each
  other, and each message counts toward the usage of the account that reads it.
- Sessions opened before the update have no address until their next prompt. Codex has no such channel and is never listed
  by `--peers`.
- The address format is what `/status` shows and Claude Code uses in replies; the docs name the `uds:` prefix, but not its
  use as `to`. `docs/verification.md` has what was tried, and `tools/docscheck` tracks the sections on the inbox socket and
  on the input of both events. If it stops working, `--peers` is what breaks, and nothing else.
- The spec said that `ListAgents` works across accounts. It does not, and the spec now says so.

## Rejected

- **A command of its own, such as `sqd peers`.** `sqd ps` lists the same sessions from the same records.
- **`claude agents --json` for each account.** It is the documented list, with names, but has no address, and starts one
  Claude Code for every account of the pool.
- **One folder of session files for all accounts, by links.** Claude Code would list them all, but squadrn would depend on
  files whose format is not documented.
- **`sqd send`.** squadrn would write to other sessions' sockets, in a format of Claude Code's own.
- **`sqd` opening the terminals.** Agent teams and agent view do that within one account; across accounts it is an
  orchestrator.
- **A skill in squadrn-core for the lookup.** Its description would be in the context of every workspace, also of those
  without `cross_session`.
- **On by default for a pool of accounts.** A pool says who pays, not that its sessions may read each other.

## Status

Accepted.
