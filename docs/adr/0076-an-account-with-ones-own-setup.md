# 0076. An account may use one's own setup

## Context

Each account is a folder of its own, and `claudeMdExcludes` keeps `~/.claude/CLAUDE.md` out of it. For a client's
account that is the point: nothing personal is sent to the client's organization. For one's own account it means
that skills, subagents, commands, instructions and MCP servers are gone the first time `claude` starts in a
workspace, and nothing said so. Many people have one of each.

## Decision

- **`own_setup = true` in `[account.<name>]`,** for Claude accounts, off unless set. sync links from `~/.claude`
  into the account's folder: `skills`, `commands`, `output-styles`, `rules` and `CLAUDE.md` where they exist, and each
  entry of `agents` by itself, since `Explore.md` there is squadrn's. The account, and workspaces whose pool has
  it, no longer exclude the user's instructions; every other account still excludes them in its own settings.
- **Links, never copies.** What is added to a linked folder is there for each account that shares it. Something of
  the same name that is in the account already stays, with `apply.kept`. Taking the key out, `account purge` and
  uninstall remove the links and nothing they lead to.
- **`own_mcp = true` is a key of its own.** Claude Code keeps the servers a user added for all projects in
  `~/.claude.json`, next to things that may be secret. squadrn does not open that file: a session gets
  `--mcp-config=` with its path, when the file exists. `remote-control` does not take the option and gets none.
- **It is said up front.** `sqd account add` names what stays out, from the names in `~/.claude` alone. `sqd init` asks,
  with no as the default, when there is something to bring. `--own-setup` sets the key.
- **Not shared:** `settings.json`, hooks, plugins and keybindings. squadrn writes keys of its own into each
  account's settings, and hooks run commands.

## Consequences

- Tried with Claude Code 2.1.358 and an API faked on this machine, looking at what a session sends: with the keys,
  a skill, a subagent, a command, `CLAUDE.md`, a rule and the tool of an MCP server; without them, in an account
  next to it, none.
- A new subagent in `~/.claude/agents` needs `sqd sync`; the linked folders do not.
- Claude Code does not start with `own_mcp` when no server was ever added for all projects: its file then has no
  `mcpServers`, and only opening it would tell. Its message says so.
- In a pool, a conversation carried from one's own account to a client's takes along what it has read.
- A squadrn older than this refuses a profile with these keys. Update every machine that shares it first.

## Rejected

- **Sharing by default.** It would send personal instructions to clients' organizations after an update.
- **Deciding by the account's name or plan.** Neither says whose account it is.
- **A key in `config.toml`,** per machine. Whose account it is does not change with the machine.
- **Copying the MCP servers.** Their environment may hold keys.

## Status

Accepted. Adds to ADR 0021 and ADR 0023.
