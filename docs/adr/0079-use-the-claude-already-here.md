# 0079. Use the Claude Code that is already set up

## Context

Every account is a folder of its own. Somebody who has used Claude Code for a year and then installs squadrn has to
sign in again, and starts with no history, settings, plugins or MCP servers. ADR 0076 links some of it back, not the
sign-in and not the history. In the other order, squadrn first, nothing is lost, so the order of two installs decides
how good the start is.

Claude Code takes most of what squadrn writes into an account's `settings.json` from `--settings` as well: the Scope of
`permissions.deny`, `permissions.disableBypassPermissionsMode`, `sandbox.enabled`, `claudeMdExcludes`,
`crossSessionInbound`, `isolatePeerMachines`, `disableDeepLinkRegistration` and `statusLine` is "Any file" (Settings
reference). `processWrapper` is "User or managed", and `CLAUDE_CODE_PROCESS_WRAPPER` does the same from the environment.
So an account can be the user's own `~/.claude` with nothing written there.

## Decision

- **An account may be the user's own `~/.claude`.** `sqd account adopt <name>` makes it so, and `--undo` takes it back:
  the account then has a folder of its own again and needs a sign-in. `sqd init` offers it when it finds a Claude Code
  signed in to claude.ai. `sqd init --yes` never adopts.
- **It is noted in `config.toml`,** as `claude = "<name>"` under `[adopt]`, not in the profile. A profile is shared, and
  on a colleague's machine such a key would make their personal sign-in the client's account. The account is in the
  profile like any other; only this machine says where it lives. One account at most.
- **`CLAUDE_CONFIG_DIR` and `ANTHROPIC_CONFIG_DIR` are unset for it,** never set to `~/.claude`: Claude Code keys the
  macOS Keychain entry to the variable, and looks for `.claude.json` inside the folder it names.
- **squadrn writes nothing in `~/.claude`.** Its settings are a file of squadrn's own, given with `--settings`. A
  `statusLine` of the user's stays. `Explore.md` is left out.
- **The workspace travels in the settings, not only in the environment.** `~/.claude` has one background service for
  every folder, and its sessions inherit `SQUADRN_WORKSPACE` from whoever started it. So the launcher takes
  `SQUADRN_WORKSPACE`, `SQUADRN_SHIM_DEPTH` and `CLAUDE_CODE_PLUGIN_DIRS` out of the environment of `daemon run`. The
  settings of each workspace already name it in their `env` (#154).
- **The launcher does not stop what is not squadrn's.** With `SQUADRN_WORKSPACE` set it works as before. Without it, a
  profile that cannot be read no longer stops the process: it may be a session outside every workspace, and the
  launcher is not told the folder.
- **`claude agents` outside every workspace gets `CLAUDE_CODE_PLUGIN_DIRS`,** on a machine with an adopted account and in
  no other case. Its `@<repo>` can start a session inside a workspace, which would have none of the workspace's
  settings. With the plugin, `guard-workspace` stops the prompt there and says to open `claude agents` in the
  workspace: for the adopted account, a session inside a workspace without `SQUADRN_WORKSPACE` is one that got no
  settings. This is a narrow exception to INV-1, whose text has to say so.
- **Commands that delete or sign out** know the difference. `account purge` refuses with a new code, `account.adopted`.
  `account logout` says that it signs Claude Code out on the whole machine, and asks. `account token` refuses.
  `self uninstall` stops the background service, since its launcher is about to go, and leaves the folder.
- **Conditions,** all read-only: the real `claude` is there in a supported version, `claude auth status` says a claude.ai
  sign-in, and the shell does not set `CLAUDE_CONFIG_DIR` itself. Otherwise squadrn says which one failed.

Settled while building it:

- **`account adopt` runs sync,** so it has sync's `--dry-run`, `--yes`, `-q` and `--json`; the JSON adds `adopted`, the
  name of the adopted account or null. `config.toml` is written last, so an interrupted run leaves the account where it
  was. The settings of its workspaces have every safety rule there too, and the next `sqd sync` puts the rest back.
- **Two files of settings.** `workspaces/<w>/settings.adopted.json` for each workspace whose pool has the account, next to
  the `settings.json` its other accounts use, and `outside.json` in the account's own folder for `sqd run --account`. They
  also carry what an account's `settings.json` has, except `processWrapper` and `claudeMdExcludes`.
- **An adoption counts only while the profile has a Claude account of that name with `auth = "subscription"`.** Otherwise
  the entry has no effect, and `sqd doctor` warns with `account.adoption_stale`.
- **`sqd sync` takes such an entry out,** and says so, also with `--dry-run`: a later account of the same name, perhaps
  another person's from a shared profile, would otherwise be `~/.claude` without anybody being asked. It leaves the entry
  while `SQUADRN_PROFILE_DIR` names a profile, which may only be tried out. `sqd account add` refuses the name with
  `account.adoption_stale` until then.
- **New codes:** `account.adopted` (1), also from `account remove`, since a later account of the same name would take
  `~/.claude` over; `account.cannot_adopt` (1) for a condition; `account.adoption_stale` (3); `launch.no_settings` (1) for
  the prompt `guard-workspace` stops.
- **`account logout` has `--yes`** for the question it asks about this account. It asks nothing about any other.
- **`sqd init` asks once.** In a new profile Enter says yes, and the workspace made next starts with `safety = "basic"`
  (ADR 0080), as this is a personal machine. In a profile that has one account already, which may be a client's, the
  question names it and Enter says no.
- **After it clones a profile, `sqd init` names the workspaces below `full`,** as `profile pull` does (ADR 0080).
- **`guard-bash` finds the level through `HOME`** for this account, which a repository cannot set. With `SQUADRN_HOME`
  set, which a repository can, every rule stays.

## Consequences

- No second sign-in, and history, plugins and MCP servers stay.
- Personal instructions and skills are used in each workspace whose pool has the account. `account adopt` lists those
  workspaces, and `workspace add` says so.
- An editor or a script that starts the real `claude` by its path gets none of the workspace's settings. For an account
  with a folder of its own, that folder still has them.
- `config.toml` with `[adopt]` is refused by an older squadrn on the same machine. The profile is not affected.
- A trusted repository can name a workspace in the `env` of its `.claude/settings.json`. In a session that `claude agents`
  opened from outside, that hides the missing settings from `guard-workspace`. A session with the workspace's settings
  is not affected, as they win.
- `config.toml` is now read also when `SQUADRN_PROFILE_DIR` is set, so a broken one stops the command there too.
- Tried with Claude Code 2.1.352 on Linux (docs/verification.md, "An account that is the user's own `~/.claude`").
  **Not tried:** the macOS Keychain, Remote Control, a session that reaches a model. Until somebody has tried the
  Keychain on a signed-in Mac, macOS does not offer this.

## Rejected

- **Copying or moving `~/.claude`.** It holds the sign-in, which squadrn does not touch (ADR 0005).
- **Linking an account's folder to `~/.claude`.** `CLAUDE_CONFIG_DIR` would be set, with the two effects above.
- **Writing the settings into `~/.claude/settings.json`.** They would apply outside every workspace.
- **A key in the profile.** See above.
- **Leaving `claude agents` as it is.** The same gap is there today for the default folder. It matters more once that
  folder is an account of a workspace.

## Status

Accepted. Adds to ADR 0003, ADR 0016 and ADR 0076.
