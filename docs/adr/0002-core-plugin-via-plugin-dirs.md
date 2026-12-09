# 0002. Load the core plugin through CLAUDE_CODE_PLUGIN_DIRS, not into account folders

## Context

squadrn ships one small Claude Code plugin, `squadrn-core`, with its hooks and skills. Every
Claude account squadrn manages is its own `CLAUDE_CONFIG_DIR`, and a machine may hold several.
The plugin has to reach every session of every account, at the version of the squadrn binary
that runs its hooks.

Installing the plugin into each account folder (for example with `claude plugin install` run
under each `CLAUDE_CONFIG_DIR`) would mean one install per account, a sync step to keep each
copy at the binary's version, and a design that relies on the plugin's user scope following
`CLAUDE_CONFIG_DIR`. An upgrade of the binary would leave old copies in place until sync ran.

Claude Code can load plugins from an environment variable instead. Per
[Create plugins](https://code.claude.com/docs/en/plugins/create.md), `CLAUDE_CODE_PLUGIN_DIRS`
lists plugin paths to load for the session, like `--plugin-dir`, from v2.1.280; project
settings cannot set it; and a folder that holds several plugins loads each subfolder with a
`.claude-plugin/plugin.json`, from v2.1.265.

## Decision

The core plugin is never installed into an account folder. The binary embeds it, and it lives
on disk at `~/.local/share/squadrn/core/<version>/plugins/squadrn-core`, one folder per squadrn
version.

- The shim sets `CLAUDE_CODE_PLUGIN_DIRS` when a Claude session starts, with the
  `core/<version>/plugins` folder of the running binary first. Neither this variable nor
  `CLAUDE_CONFIG_DIR` is written to any file.
- When that folder is missing, for example just after an upgrade, the shim unpacks the
  embedded plugin into a temporary folder and renames it into place in one step. This is the
  only write the shim makes; if it fails, the shim stops with `state.core_missing`.
- `sqd sync` also writes the folder, renders `hooks.json` with the absolute path of the
  binary, keeps the folder of the previous version so a downgrade still works, and removes
  older ones.
- `doctor` checks that `claude plugin list --json` shows `squadrn-core@inline` enabled
  ([Plugin loading](https://code.claude.com/docs/en/plugins/loading)).

## Consequences

- The plugin's version always matches the binary that runs its hooks; upgrading the binary
  needs no sync for the plugin.
- The design does not depend on whether user scope follows `CLAUDE_CONFIG_DIR`.
- Shared or project plugins stay out of the core plugin; ADR 0007 sends them through the
  official marketplace.
- An administrator can turn plugin folders off with managed settings. The spec lists passing
  `--plugin-dir` from the shim as a fallback; the code does not do this today. `doctor`
  reports the case as `plugin.not_loaded` (ADR 0023).
- ADR 0015 refines the variable: the shim puts squadrn's folder first and keeps the user's own
  folders after it without duplicates. The code also drops entries that point at another
  squadrn version's core folder.
- ADR 0017 makes the shim render `hooks.json` when it unpacks the plugin.

## Status

Accepted, 2026-12-02, recorded from the design spec.
