# 0024. Management commands: account list and show, Console sign-in, workspace accounts, ide wrapper, profile status, signed pulls

## Context

The spec lists the management commands (`init`, `account`, `workspace add`, `profile`,
`ide vscode`) and their main flows, but building them raised questions it leaves open:

- **Viewing accounts and the profile.** The command tree has `account list | show` and
  `profile status | path`, but neither the output nor the JSON is specified.
- **Claude Console sign-in.** `claude auth login` signs in to a claude.ai subscription by
  default; `--console` signs in to the Claude Console for API usage billing, and `--email`
  fills in the address ([CLI reference](https://code.claude.com/docs/en/cli-reference.md),
  `claude auth login`). An account with `plan = "api"` and `auth = "subscription"` is a
  Console account, which the default flow does not reach.
- **Workspace accounts.** `workspace add` appends a table, but a workspace with no account
  runs no agent, so the user had to edit the file right after.
- **How an editor reaches the shim.** The Claude Code extension starts the program named by
  `claudeCode.claudeProcessWrapper` with its bundled binary as the first argument when it
  has one (VS Code docs, "Extension settings"). The shim takes the agent's arguments, not a
  binary path.
- **Removing the PATH line.** `init` appends a line to a file the user keeps editing. A
  whole-file backup would undo the user's later edits on uninstall.
- **`require_signed`.** `config.toml` can ask for signed profile commits, but no error code
  says that a commit is not.
- **Problem lists.** The reason line of `profile.invalid` says "Fix each problem listed
  above", but nothing printed the problems.

## Decision

1. **`account list` and `account show`.** The list prints NAME, AGENT, PLAN, AUTH, DIR;
   JSON `accounts: [{name, agent, plan, auth, config_dir}]`. Show prints the account's rows
   and the workspaces that use it; JSON `account: {name, agent, plan, auth, secret,
   identity, config_dir, workspaces}`. The secret is the reference, never a value.
2. **Console accounts sign in with `--console`.** `account login` adds `--console` when
   the Claude account's plan is `api`, and `--email <identity>` when the account has an
   identity. `account add` warns when a second Console account without an API key is
   added, as the Authentication docs say two of them cannot be kept apart by folder.
3. **`workspace add --claude <account> --codex <account>`.** The profile's own rules check
   the accounts, so a wrong one fails with `profile.invalid`, as the spec's stop column
   says.
4. **The `claude-ide` link.** `ide vscode install` makes `claude-ide` in the shim folder,
   a link to squadrn like `claude` and `codex`, and points the setting of each installed
   editor (VS Code, Insiders, VSCodium, Cursor, Windsurf) at it. Called by that name,
   squadrn plans as the `claude` shim for the current folder and execs the binary the
   extension passed, or `claude` on PATH when it passed none. Install edits only settings
   files that exist, with a small JSON-with-comments editor that keeps every other byte,
   never replaces a value it did not write, and records the key in the manifest under the
   setting's name. Uninstall removes only a value that still hashes to what squadrn wrote;
   a settings file it cannot read keeps its record and the link. An editor session counts
   as interactive though it has no terminal, so the project's settings load as in a
   terminal, and a bundled binary needs no `claude` on PATH. Once the link exists, `sync`
   keeps it pointing at the current binary, like the `claude` and `codex` links.
5. **`profile status` and `profile path`.** Status uses no network: rows profile, remote,
   branch, trusted, head, state; JSON `{dir, remote, branch, trusted_commit, head, clean,
   untrusted_commits}`. Path prints the absolute folder, so `cd "$(sqd profile path)"`
   works; JSON `{path}`.
6. **A `line` field in manifest entries.** The PATH line is recorded by the exact text
   appended (`# added by squadrn` and the `export` line), so uninstall can take that text
   out and keep the rest of the file.
7. **`init` asks for the profile.** Without `--profile` or `--template`, `init` asks
   `Git URL of the profile (empty to start from a template):` when it has a terminal, and
   stops with exit 2 when it does not. It pins `trusted_commit` only for a profile it put
   in place, or when none is pinned: commits since then go through `profile pull`.
8. **`profile.unsigned` (exit 1).** With `require_signed = true`, `profile pull` runs
   `git verify-commit` on each new commit before anything changes, and stops at the first
   that fails.
9. **New plain texts.** The Console warning, the advice to log out before a purge, the
   line for a nested workspace, and the headers of the pull review are added to the spec's
   table of plain texts.
10. **Problems are listed.** Any command that fails with `profile.invalid` prints each
    problem as `  <key path>: <message>` on stderr before the error, as its reason line
    says.

## Internal choices, no observable change

- The JSON Schema is generated by a test (`make schema`) from the profile types by
  reflection, with the value lists the decoder uses; a second test ties every key to one
  the decoder reads. No new dependency.
- `profile.Parse` validates a profile held in memory with the file list of its commit, so
  `profile pull` checks the new commit before the working tree changes; `init --profile`
  runs the same check on the cloned commit.
- Git runs with `core.hooksPath=/dev/null`, `core.fsmonitor=false` and
  `protocol.ext.allow=never`; clones skip submodules; diffs pass `--no-ext-diff
  --no-textconv`. A clone URL follows `--`, so it cannot be read as an option.
- `config.Set` writes top-level keys of `config.toml` line by line and keeps the rest.

## Consequences

- The VS Code extension's working folder when it starts the wrapper is not verified: if it
  is not the opened folder, the session gets the account of whatever folder it is.
- The `authMethod` that `claude auth status` reports after a Console login is not in the
  docs; `account login` compares it with `subscription` like any other.
- A profile repository cannot hold `.gitignore`, which the data-only rule forbids.
