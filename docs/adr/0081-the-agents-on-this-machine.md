# 0081. Talk about the agents on this machine

## Context

squadrn knows two agents and speaks of both, whatever is installed. On a machine with neither, on 2026-12-31:

- `sqd init` warns about claude and codex, warns about the programs of Claude Code's sandbox, and ends with
  `Next: sqd account add claude <name>`. None of that helps before an agent is there. Somebody who will never use Codex
  is told about it each time.
- With only Codex installed, init's guide still asks "Add a Claude account now?" and has no question for Codex.
- `codex` prints `codex is not installed` and exits 4. A shell exits 127 for a command that is not there (POSIX, Shell
  Command Language, "Exit Status for Commands"), and scripts look for that.
- `sqd workspace add <name>` finds the account by itself only for Claude Code. With one Codex account it still asks for
  `--codex`.
- No command says which agents squadrn found.
- Who installs squadrn first and Claude Code later types `claude` and gets it without squadrn, and nothing says so.

The shims themselves are right: both are always there, and the real agent is looked up at each start, so an agent
installed later works at once.

## Decision

### `sqd agent list`

```text
AGENT   VERSION  ACCOUNTS  STATE
claude  2.1.352  2         ready
```

- **It lists the agents that are installed, and those the profile has an account for.** `--all` lists every agent squadrn
  knows. With nothing to list it prints what `sqd init` prints then (below).
- **STATE** is the first that applies:

  | State | `--json` | When |
  | --- | --- | --- |
  | `not installed` | `not_installed` | No such program on PATH but the shim |
  | `unknown version` | `unknown_version` | `--version` gives nothing squadrn can read |
  | `too old`, `too new` | `too_old`, `too_new` | sync would stop (ADR 0032) |
  | `no account` | `no_account` | The profile has no account for it, or there is no profile yet |
  | `ready` | `ready` | Otherwise. Sign-ins are what `sqd account list --status` checks |

- **`Next:`** follows for an agent the profile uses that is not `ready`: how to install it, or `sqd doctor`.
- **`--json`** always has every agent, in `agents`: `name`, `installed`, `needed` (the profile has an account for it),
  `version`, `binary`, `accounts` (names), `state` and `install_url`. `version` and `binary` are null when not known.
- It exits 0 whatever it finds, reads the approved profile as `sqd account list` does, and works before `sqd init`. It
  runs `--version` of each agent, and nothing that uses the network.

### `sqd init`

- **It warns about a missing agent only when the profile has an account for it.** The sandbox is checked only when Claude
  Code is installed or the profile has an account for it.
- **With no agent installed and no account in the profile** it still makes the shims and the profile, asks nothing about
  accounts, exits 0 and ends with this; `next` in `--json` is `["sqd init"]`:

  ```text
  No coding agent is installed yet. Install one, then run sqd init again:
    claude  https://code.claude.com/docs/en/setup
    codex   https://learn.chatgpt.com/docs/codex/cli
  ```

- **The guide sets up the first agent that is installed,** in squadrn's order: with Claude Code there all is as today, and
  with only Codex it asks for a Codex account and gives the workspace that one. `Next:` without the guide names the
  same agent, and so does `sqd` alone while the profile has no account. It does not ask about a second one.
- **The guide ends with an agent that can start:** the first installed one its workspace allows, or how to install the
  workspace's agent when none is there, as after cloning a team's profile on a new machine.
- **It offers a sign-in only for an agent that is installed,** in `Next:` too, and none for an `oauth-token` account: sync
  says when its token is missing. `sqd` alone names an installed agent of the workspace, or how to install one.
- **A profile that has accounts but none of Claude Code needs no sandbox,** even with Claude Code installed.

### `sqd workspace add`

- **Without `--claude` or `--codex` it takes the only account of one agent, no longer always Claude Code** (ADR 0044): the
  first agent the profile has an account for, one that is installed before one that is not. With several accounts of that
  agent it asks, or names them, as before (ADR 0045). With Claude Code installed and an account for it nothing changes.
- **init's guide offers a workspace for the same account.**

### The shim

- **An agent that is not installed and that the profile does not use exits 127,** with a new code, `agent.not_installed`:

  ```text
  error: codex is not installed
    Nothing in your profile uses it; squadrn's codex command is there for when you install it.
    Run: xdg-open https://learn.chatgpt.com/docs/codex/cli
  ```

  So does `SQUADRN_DISABLE=1 codex`, which asks for what happens without squadrn; its second line starts with
  `SQUADRN_DISABLE=1 looks for it past squadrn`, since the profile may well use the agent. An agent the profile uses keeps
  `dependency.missing` and 4, as does a profile that cannot be read. `sqd run`, `sqd which` and the program an editor
  extension starts (ADR 0024) keep 4 too.
- **It says once that an agent runs without squadrn.** When the approved profile has no account for the agent, the command
  opens a session, and stdout and stderr are a terminal, the shim prints one line on stderr and starts the agent as
  always:

  ```text
  claude runs without squadrn: your profile has no claude account. To add one: sqd init
  ```

  With accounts of another agent in the profile the command is `sqd account add claude <name>`. It is once for each agent
  on a machine: an empty file in `~/.local/state/squadrn/hinted/` marks it, made before the line is printed. When it
  cannot be made, nothing is printed. Never in an editor, with `SQUADRN_DISABLE=1`, or in a nested start.
- **The `Run:` line for a missing agent says `xdg-open` on Linux,** as other messages do. Today it says `open`, which not
  every Linux has.

## Consequences

- Nobody is told about an agent they neither have nor need, and the order of installs does not matter: squadrn first
  ends with what to install, and later with one line that says how to go on.
- Scripts that take 4 from the shim for "not installed" see 127 when the profile does not use the agent. The changelog
  says so.
- On a machine with only Codex, a profile that also has a Claude account now gives a new workspace its Codex account when no
  flag says otherwise. A script that must have one or the other names it.
- `command -v codex` still finds the shim on a machine without Codex. A script that needs to know can run it or use
  `sqd agent list --json`.
- The shim may write one empty file, once. It costs nothing in a workspace, and one lookup outside when the profile has no
  account for the agent.
- Agents come from one list and `agents.toml`. A new one shows up in all of this with its adapter and its entry there, and
  a test asks for both.

## Rejected

- **`sqd agents`.** Command nouns are singular and take a verb, as `account list` does, and `claude agents` is Claude
  Code's own view of its sessions.
- **`sqd providers`.** squadrn and the docs of both tools say "agent"; one agent can have several providers of models.
- **A shim only for installed agents.** `command -v` would be right, but an agent installed later would run on the default
  account, without a word, until the next `sqd sync`.
- **127 for every missing agent.** Where the profile needs it, that is a machine not set up yet, which 4 says.
- **A question for each installed agent in the guide.** More to answer for the many who have both and want one.
- **The one line at every start.** Using an agent without squadrn is a choice too.
- **Plugins for other agents.** A profile holds data only (ADR 0007), and foreign code would run next to sign-ins.

## Status

Accepted.
