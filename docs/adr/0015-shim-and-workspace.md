# 0015. Shim and workspace: environment, failures and output

## Context

Building the shim, the launcher and the commands `env`, `run`, `which`, `statusline`,
`workspace list` and `workspace show` hit points where the spec left an observable
behavior open or conflicted with the current Claude Code docs. The owner approved items 1
to 9 on 2026-12-05. Item 10 resolves a contradiction inside the spec and is recorded here
for the owner to confirm.

## Decision

1. **`CLAUDE_CODE_PLUGIN_DIRS` goes first and keeps the user's folders.** The variable is a
   `:`-separated list (Create plugins, v2.1.280 or later). The shim puts
   `core/<version>/plugins` first and keeps what the user already set after it, without
   duplicates. Replacing the value would silently drop the user's plugins.
2. **`workspace.not_synced`** (exit 1, `Run: sqd sync`): the workspace's account folder or,
   for Claude, its `--settings` file is missing. Running without them would use an empty
   account or no workspace layer.
3. **The shim fails closed.** A missing or invalid profile stops it with
   `profile.not_found` or `profile.invalid`; an invalid `config.toml` stops it with the new
   code `config.invalid` (exit 1). Running the agent anyway would use the default account
   in a client's repository.
4. **Package boundaries.** `shim` also uses `assets` (the embedded plugin), `compat` (the
   non-session lists) and `ui` (printing an error). `internal/assets` arrives now with only
   `plugin.json`. `agent/claude` and `agent/codex` arrive with the environment and launch
   arguments only; the rest of the adapter waits for its own milestone.
5. **`internal/config`** reads `config.toml`. It now knows only `profile_dir`; other keys are
   ignored until a milestone uses them.
6. **Unknown names are usage errors.** `run --account` with an unknown account, or one of
   the other agent, and `workspace show` with an unknown workspace are `usage.invalid` with
   the details `unknown account "x"`, `account "x" is a codex account`, `unknown workspace
   "x"`, and the nearest name suggested when one is within two edits. A missing argument
   is `missing agent name` or `missing workspace name`.
7. **`run --account` works outside a workspace.** The account's variables are set and no
   `--settings` is inserted, since there is no workspace layer. Without `--account`, `run`
   outside every workspace stops with `workspace.not_found`. `run` ignores
   `SQUADRN_DISABLE` and `SQUADRN_SHIM_DEPTH`: it is asked for by name.
8. **Output formats.**
   - `which`: one sentence giving the reason, then a two-column table with the rows
     `workspace`, `account`, `binary`, `settings`, `args`, `env` (one line per variable,
     `NAME=value` or `unset NAME`), `reason`. JSON follows the spec's data table; empty
     values are `null`. A workspace that does not allow the agent is the answer, so it exits
     0. A missing binary or `workspace.not_synced` is explained, then reported with its own
     exit code.
   - `workspace list`: the spec's table; `-` for an agent that is not set. JSON gives
     `null` instead.
   - `workspace show`: a two-column table; JSON
     `data.workspace {name, dir, claude, codex, policy, client, agent, settings_file}`.
   - `statusline`: `{workspace} ({account})`, or nothing when the session has no squadrn
     variables. It always exits 0, because Claude Code hides the line of a failing command.
     The `·` separator first proposed was replaced because every catalog string must be
     ASCII.
9. **`io.run`**: a failed `exec` of the real binary is `state.io_failed` with the verb
   "run".
10. **The shim always protects the child from itself (to confirm).** The spec says that
    with `SQUADRN_DISABLE=1` and outside every workspace the shim runs the real binary
    "without changing anything", but its anti-recursion section requires removing the shim
    folder from `PATH` and setting `SQUADRN_SHIM_DEPTH` before every exec. If neither were
    done, a version manager's own shim that looks `claude` up on `PATH` would reach
    squadrn's shim again forever (INV-8). The shim therefore does both in every branch, and
    changes no account variable and no argument there. Only the folder holding squadrn's
    own links leaves `PATH`.

## Consequences

- A user with their own `CLAUDE_CODE_PLUGIN_DIRS` keeps those plugins in a workspace.
- A machine whose profile breaks stops running agents until the profile is fixed, which is
  louder than running the wrong account. `SQUADRN_DISABLE=1` stays the way out.
- Scripts can rely on `sqd which --json` and `sqd workspace show --json`.
- Outside every workspace, a child process sees `SQUADRN_SHIM_DEPTH=1` and a `PATH` without
  the shim folder. A nested `claude` started by that child does not go through the shim
  resolution again, as for every other branch.
- Spec sections updated: the dependency direction, the code layout, the `agent`, `shim`,
  `workspace` and `config` contracts, shim steps 1, 4 and 5 and the environment sample, the
  launcher, the command tree, the JSON data table, the extra strings list, the Makefile
  table, the verification list, the effort values left from ADR 0014, and the ADR table.
