# 0061. Claude Code commands its help leaves out: Remote Control and the self-hosted ones

## Context

In a workspace the shim puts `--settings <file>` in front of the user's arguments, unless the first
one is a command that opens no session: one compat lists, or one sync read from `claude --help`
(ADR 0016). Four commands of the CLI reference are in neither, so the shim took them for a prompt.
With Claude Code 2.1.358:

- `claude remote-control` and its alias `claude rc` refuse to start: `--settings` before the name
  "is not carried over to the sessions Remote Control starts" (Claude Code docs, Remote Control).
- `claude self-hosted-runner` and `claude self-hosted-agent-proxy` are commands only right after
  `claude`; with a flag in front their name becomes a prompt, which opens a session.

Remote Control takes `--settings <file>` after its name, from v2.1.321, and applies it to the
sessions it serves.

## Decision

- **`remote-control` and `rc`** get the workspace layer right after their name:
  `claude remote-control --settings <workspace file> <the user's arguments>`. Leaving it out would
  start sessions without the workspace's rules (INV-10). `--setting-sources user`, which the shim
  adds without a terminal, is left out: people drive these sessions, and the command does not
  document it.
- **`self-hosted-runner` and `self-hosted-agent-proxy`** keep their arguments as typed, like the
  other commands that open no session. The account still applies.
- compat gets a list for the first kind, `server` in `agents.toml`; the shim checks it before the
  other lists and the help cache.

## Consequences

- The four commands work in a workspace, from a terminal and from a service.
- Remote Control reads the file once, at start. After a sync changes the workspace's settings it starts
  no new session until it is restarted, as its help says.
- With Claude Code 2.1.293 to 2.1.320, Remote Control stops on the unknown argument. It did not
  start there before either, and starting without the rules would be worse.
- A global flag typed before the name, as in `claude --verbose remote-control`, still counts as a
  session, and Claude Code refuses it as it did.
- Sessions a self-hosted runner starts do not get the workspace layer: they are the organization's
  cloud sessions, set up by its environment.
- Observable: the arguments the shim passes for these four. Tests: `TestPlan_InsertsArgsRightAfterTheName`,
  `shim_remote_control_settings_after_name`, `shim_non_session_subcommands_keep_args`.

## Rejected

- **Keeping `remote-control` as typed.** It would start, and quietly drop the workspace's deny rules,
  sandbox domains and model from every session it serves.
- **Reading the commands from the CLI reference.** sync opens no network connection (INV-9).
  docscheck tracks that page, which is how the gap was found.

## Status

Accepted. Extends ADR 0016.
