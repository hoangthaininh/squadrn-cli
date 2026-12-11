# 0029. Security hardening of hooks, secrets, the profile and the environment

## Context

A security review found places where squadrn ran or printed more than a user would expect:

- `gate-typecheck` ran the preset of the nearest lockfile (`pnpm typecheck`, `npm run
  typecheck`, `uv run mypy .`, `go vet ./...`) on every Stop when the workspace set no
  `gate.command`. Hooks run outside Claude Code's sandbox, and the model can edit
  `package.json`, so a repository chose code that ran with the user's full access.
- `squadrn internal secret-resolve <account>` prints an API key whenever stdout is a pipe,
  which is how `apiKeyHelper` reads it. Inside a session, `… | cat` put the key in the
  transcript.
- In a workspace that allows one agent, the other agent's variables (`CODEX_HOME`, or
  `CLAUDE_CONFIG_DIR`, `ANTHROPIC_CONFIG_DIR`, `CLAUDE_CODE_PLUGIN_DIRS`) inherited from a
  parent session survived, so a nested agent could run with another workspace's account.
- Input over 1 MiB or not JSON let every hook pass, guard-workspace included, which is
  designed to fail closed.
- `trusted_commit` was informational: sync and the shim read the working tree, and nothing
  said when its HEAD was a commit nobody approved. `init --profile` pinned the cloned HEAD
  even with `require_signed = true`.
- URLs with credentials (`https://user:token@host/…`) were printed as given, and
  `config.toml` ignored unknown keys, so a typo of `require_signed` turned the check off.
- guard-bash missed `rm -rf "${HOME:?}"`, reading `.env` with `grep`, `sed`, `awk`,
  `base64`, `xxd`, `od` or `strings`, and `git push` forms that delete remote branches.
- A Stop hook whose binary is gone exited 2, which on Stop means "keep working": the session
  looped. The shim never repaired a core folder of the running version.
- The `handoff` skill could be loaded by the model on its own and write `HANDOFF.md` into a
  client's repository.

## Decision

- **Gate.** `gate-typecheck` runs only `[workspace.<name>.gate].command`; without it, it runs
  nothing, outside workspaces and without a profile too. `toolchains.toml` keeps the `gate`
  field: `sqd workspace add` appends the first detected toolchain's command as a commented
  `[workspace.<name>.gate]` table, which the user turns on by removing the `#`.
- **secret-resolve.** The account's `settings.json` gets the deny rule
  `Bash(* internal secret-resolve *)`. Deny rules match any subcommand of a compound command
  and past leading assignments and the built-in wrappers (Permissions, "Compound commands"
  and "Wrappers"), and the leading `*` covers `squadrn`, `sqd` and an absolute path.
  guard-bash also blocks a command named `squadrn` or `sqd` (any path) with a
  `secret-resolve` argument, and any command given both `internal` and `secret-resolve`, which
  covers `"$BIN" internal secret-resolve`. The rule is a safety net, as the rest of
  guard-bash.
- **No refusal by environment.** The Environment variables page says `CLAUDECODE=1` is set for
  the Bash tool, hooks, the status line and stdio MCP servers; it does not list
  `apiKeyHelper`, and does not say the helper runs without it. A Claude Code started from a
  session's Bash tool inherits `CLAUDECODE=1`, so its helper would see it too. Refusing on
  that variable could break the key exchange it protects, so `secret-resolve` does not check
  it.
- **Environment.** `Machine.Env` unsets every variable the adapter of a disallowed agent
  would set. `sqd env` and `sqd which` show the `unset` lines.
- **Hook input.** Input a hook cannot read follows the hook's panic policy: guard-bash and the
  gate let the event pass, guard-workspace blocks with `hook.bad_input`.
- **Approved profile.** (Superseded in part by ADR 0037: sync now refuses, and agents and
  hooks read an approved snapshot.) `sqd sync` warns, and `sqd doctor` reports, the new code
  `profile.not_approved` (exit 3) when the profile HEAD is neither `trusted_commit` nor a
  commit before it. With nothing new upstream, `sqd profile pull` checks the commits from
  `trusted_commit` to HEAD, shows them with their diff, asks `profile.confirm_local` and pins
  HEAD, so the warning's hint always works. A pull with new upstream commits shows the diff
  from `trusted_commit` when it is an ancestor, so local commits are not hidden. With
  `require_signed = true`, `sqd init --profile` runs `git verify-commit` on the commit it
  pins and stops with `profile.unsigned`, keeping the clone.
- **URLs.** `init` ("Cloning …"), the `profile pull` question and `profile status` (text and
  JSON) print the URL with the password, or a user name alone, replaced by `***`.
- **config.toml.** A key outside `profile_dir`, `trusted_commit`, `require_signed`,
  `[ui].color`, `[log].level` and `[gate].default_timeout` is `config.invalid`, with the key
  and its line.
- **guard-bash.** `${HOME:?}`, `${HOME?…}`, `${HOME:-…}`, `${HOME-…}`, `${HOME:=…}` and
  `${HOME=…}` count as `$HOME`. `base64`, `xxd`, `od`, `strings` and `hexdump` join the file
  readers. `grep`, `egrep`, `fgrep`, `rg`, `sed`, `awk` and their variants are checked on the
  files they read: every operand when an option gives the pattern or program, else all but
  the first, so `grep -rn .env src/` still runs. `git push` with `--delete`, `-d`,
  `--mirror`, `--prune` or a `:branch` refspec after the remote is blocked with its own
  reason, `--force-with-lease` or not.
- **Stop hook.** When the binary is missing, the Stop command prints `hook.binary_missing`
  and exits 0; the blocking hooks keep exit 2. The shim compares the rendered `hooks.json`
  with the one in `core/<version>` and unpacks the folder again when they differ.
- **handoff.** The skill has `disable-model-invocation: true` (Skills, "Frontmatter
  reference"), as `commit-message` does; the user runs `/handoff`.

## Consequences

- A workspace that relied on the implicit gate has none until its profile names a command.
  The eval `gate-blocks-unfinished-work` relied on the implicit `go vet` and is removed: a
  fixture workspace with a gate command makes guard-workspace refuse the eval session, which
  does not run through the shim, and an eval can set only `EVAL_*` variables. The Go tests of
  gate-typecheck cover the gate. The eval `handoff-writes-six-sections` asks with
  `/squadrn-core:handoff`.
- New user-visible strings: `profile.not_approved`, `profile.confirm_local`,
  `hook.bad_input`, `hook.bash.push_delete`, `hook.bash.api_key`. The deny list of every
  Claude account gains one rule at the next sync.
- A config file with a key squadrn does not know stops the shim, as any `config.invalid`
  does; the reason says which line to fix.
- The shim renders the plugin templates on each start to compare `hooks.json`; the work is in
  memory, with one small file read.
