# 0003. Choose the account with a shim when the agent starts, not with .envrc

## Context

Each project directory must run Claude Code and Codex with the account its workspace names:
the right `CLAUDE_CONFIG_DIR` and `CODEX_HOME`, and no stray credential variable from the
shell. An earlier design wrote an `.envrc` per workspace and relied on direnv. Review found
that it:

- wrote files into project folders and client repositories, where an `.envrc` could be
  committed by mistake;
- depended on direnv being installed and hooked into the shell;
- broke silently when a nested repository had its own `.envrc`, because direnv loads only the
  nearest one, so the account variables vanished and the agent ran with the wrong account;
- needed `direnv allow` after every change, including every upgrade of the binary, since the
  file held the plugin version (a `core/current` link was considered to avoid that).

## Decision

The account is resolved when the agent starts, by a shim. `~/.local/share/squadrn/shims/`
holds links named `claude` and `codex` that point at the `squadrn` binary; `sqd init` puts the
folder first on `PATH` through one line in the shell's startup file, after asking. Called as
`claude` or `codex`, the binary:

1. finds the real agent binary on `PATH`, skipping its own folder and anything that resolves
   to squadrn;
2. resolves the workspace from the current directory by the longest normalized prefix;
3. outside every workspace, runs the real binary without changing account variables or
   arguments;
4. inside a workspace, sets the account's variables, unsets every variable that would pick
   another credential source, inserts the workspace layer's arguments right after the command
   name for commands that open a session, and replaces itself with the real binary.

Sessions that Claude Code starts by itself, without `PATH`, go through a launcher set as
`processWrapper` in the account's settings
([Corporate launcher](https://code.claude.com/docs/en/corporate-launcher)).

Five reasons: no file is written into a project or client repository; no direnv dependency;
a nested `.envrc` no longer matters because the account is resolved at run time; there is no
`direnv allow` step; and an upgraded binary uses the plugin of its own version (ADR 0002).

## Consequences

- squadrn never writes `.envrc`. A user who wants the variables in the shell adds
  `eval "$(sqd env)"` to their own `.envrc`.
- `SQUADRN_DISABLE=1` is the deliberate way out of the shim.
- An IDE extension that runs its own bundled binary, or a `claude-cli://` deep link, does not
  go through the shim; the README says so, and `doctor` checks that the shim folder is first
  on `PATH`.
- `sqd which` explains what the shim would do in the current folder.
- ADR 0015 sets how the shim fails and that it always removes its folder from `PATH` and sets
  `SQUADRN_SHIM_DEPTH`. ADR 0016 and ADR 0017 move cross-workspace checks into the
  `guard-workspace` hook, with the launcher as an early check. ADR 0018 lets the shim resolve
  again in another workspace. ADR 0024 adds the `claude-ide` link for editor extensions.

## Status

Accepted, 2026-12-02, recorded from the design spec.
