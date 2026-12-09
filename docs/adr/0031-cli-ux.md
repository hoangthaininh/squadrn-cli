# 0031. Command-line UX: hints that run, flag mistakes as usage errors, problems in JSON

## Context

A review of the commands as a user meets them found output that pointed the wrong way:

- The `Run:` line of `usage.confirmation_required` was `sqd {command} --yes` with only the
  command path, so `sqd account purge old-claude` suggested `sqd account purge --yes` and
  `sqd sync -w acme` suggested `sqd sync --yes`, which syncs every workspace.
- Cobra's own errors escaped the catalog: `sqd init --profile x --template` (two flags in a
  mutually exclusive group) and an argument to `internal render-plugin` printed
  `internal.unexpected`, "This is a bug in squadrn".
- `profile.invalid` printed its problems only in text mode. `--json` and `sqd doctor` said
  "profile has 2 problems" without the list.
- A mistyped flag of `account add` (`--plan maxx`, `--auth wif --plan max`) or
  `workspace add` (`--claude nobody`, an account of the other agent) was reported as a
  profile problem with exit 1 and "edit squadrn.toml". A duplicate name was `account.exists`
  (exit 1) for accounts and `usage.invalid` (exit 2) for workspaces.
- `workspace add` printed its "nested" notice before checking anything, even for the same
  folder, and accepted neither `--claude` nor `--codex`, which makes a workspace where every
  agent stops with `workspace.agent_not_allowed`.
- `account purge` advised `sqd account logout <name>`, which cannot work for an account the
  profile no longer has, took no lock, left a Claude account's background supervisor
  running, and deleted only the Claude folder when a name existed under both agents.
- `account add` printed two `Next:` lines, one a `git diff` that shows nothing for an
  untracked profile. Sync headed workspace-layer files with "Plan for account".
- `shim.not_first` read "claude on PATH is not found, not the squadrn shim" when the agent
  was missing; `state.core_missing` said "could not be written" when nothing had tried;
  `state.invalid` pointed back to `sqd doctor`; `secret check --json` hinted at itself.
- `sqd which` stopped with no explanation when the agent binary was missing.
- The root help showed only `sqd version`; `statusline`, run by Claude Code, was listed for
  people; flags showed `string` as their value; example columns were padded by hand and had
  drifted; `sqd wokspace --help` printed the root help with exit 0.
- The spec listed a global `-v`/`--verbose` that nothing implemented, and a `skip` level no
  check used.

## Decision

- **Confirmation hint.** The `Run:` line is `sqd {command_line}`: the arguments as typed,
  each quoted for a shell, with `--yes` added before any `--`.
- **Cobra errors.** After a command fails, an error from cobra's flag groups is
  `usage.invalid` with the detail "--profile and --template cannot be used together"; any
  other group error is the generic flag error. `render-plugin` takes no argument through
  the same check as every other command. A flag error honors `--json` wherever it stands on
  the command line, when the command has `--json`. `sqd <name> --help` on a command with
  subcommands reports an unknown `<name>` the way it does without `--help`.
- **Problems.** `msg.Error` carries `Problems`; text mode prints them before the error, and
  the JSON error gains `problems`, an array of `{path, message}`, left out when empty.
  `sqd doctor` lists them under its `profile` line.
- **Flags first.** `account add` checks `--plan` against the plans and that `--auth wif`
  has `--plan api`; `workspace add` checks that each of `--claude` and `--codex` names an
  account of that agent, and that the folder is not already a workspace's own. Each is
  `usage.invalid` (exit 2) with a catalog reason; the whole table is still checked by the
  profile rules before the notice and the question.
- **Duplicate names.** Both are a conflict with the profile, not a malformed command line:
  `account.exists` stays, and the new code `workspace.exists` (exit 1) replaces
  `usage.invalid` for workspaces.
- **Agentless workspace.** `workspace add` without `--claude` or `--codex` is
  `usage.invalid`. A workspace that forbids every agent is still possible by editing
  `squadrn.toml`; `SQUADRN_DISABLE=1` already covers running an agent unchanged.
- **Purge.** `account purge` takes the state lock, prints the agent's own sign-out for the
  folder (`env SQUADRN_DISABLE=1 CLAUDE_CONFIG_DIR=<dir> claude auth logout`, or
  `CODEX_HOME` with `codex logout`), stops the Claude supervisor as `self uninstall` does,
  and with a name under both agents deletes both after a warning. `uninstall.purge_hint`
  says to answer no and sign out first.
- **Next steps.** `account add` prints one `Next:`, `sqd workspace add <name> --dir <path>
  --<agent> <account>`, in the order of the docs. Sync groups workspace-layer files under
  the new heading `plan.workspace`, "Plan for workspace X"; `state.Change` gains a display
  field `Workspace`. The JSON of sync is unchanged.
- **Messages.** New code `shim.missing` (exit 3) for an agent found nowhere on `PATH`.
  `shim.not_first` says to open a new shell after `sqd init`. `state.core_missing` reads
  "are missing or out of date" and doctor says "not unpacked yet" when the folder does not
  exist. `state.invalid` says to move the file aside. `secret.unresolved` has no command
  hint; its note names the fix and `sqd secret check`, and `secret check` prints it after
  its summary. `ide vscode uninstall` says when it only forgot changed settings, and the
  status JSON gains `readable`.
- **which.** A missing binary no longer hides the rest: the table marks the binary
  `(missing)`, JSON has `real_binary: null` and the new `binary_found`, and the command
  ends with `dependency.missing`, exit 4.
- **Help.** Root examples are `init --template`, `workspace add`, `sync` and `doctor`.
  `statusline` is hidden from the command list and keeps its reference page. Flags name
  their value (`--auth method`, `--plan plan`, `--secret ref`, `--dir path`,
  `--claude account`, `--codex account`, `--profile url`, `--account name`). The help
  aligns example descriptions itself, so the catalog holds one "command  description" pair
  per line without padding.
- **No `-v`.** The flag is dropped from the spec rather than implemented: every command
  already prints its result and its problems, and no detail line was ever written. The
  `skip` level, `Printer.Verbose`, `Options.Verbose`, `ColorEnabled` and
  `ApplyOptions.DryRun` go with it.
- **Terminology.** User-facing strings say "folder", as the rest of the catalog does.
- **Doctor.** When squadrn cannot describe its own binary, doctor reports a failed
  `squadrn` check and runs the checks that do not need it.
- **State.** Each appended line has its own manifest entry, so uninstall removes the `PATH`
  line of every `init`, newest first. At uninstall, a settings file that is a link or not
  JSON is kept with a notice instead of failing the plan, and a settings file left as `{}`
  is deleted. Sync sweeps `.sqd-tmp-*` and `.sqd-unpack-*` older than an hour from the core
  and shim folders. `--purge` keeps no backup for a file inside the account folders it
  deletes. A relative `SQUADRN_HOME` is still ignored, now with a warning. Uninstall
  deletes the state folder, lock file included, before it releases the lock.

## Consequences

- Scripts that parsed the `Run:` line of `usage.confirmation_required` see the full command.
- Scripts that relied on exit 1 for a flag mistake of `account add` or `workspace add`, or
  on exit 2 for a duplicate workspace, see the new codes. JSON keys are only added.
- New strings: `plan.workspace`, `purge.both`, `purge.logout.claude`, `purge.logout.codex`,
  `ide.forgot`, `doctor.core.not_unpacked`, `doctor.host_failed`, `config.relative_home`,
  the `usage.*` details and reasons of the new checks, and the commands and URLs moved into
  the catalog (`update.*`, `uninstall.homebrew`, `url.*`).
- `state.IOError` stays for `internal/profile`; every caller in `cli` uses `msg.IOError`.
- A manifest with two lines in one file is not readable by an older squadrn, which allows
  one entry per path; only a second `init` with another shim folder writes one.
