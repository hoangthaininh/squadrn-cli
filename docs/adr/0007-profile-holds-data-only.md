# 0007. The profile holds data only; shared plugins go through the official marketplace

## Context

The profile is a git repository, often shared by a team, that says which account handles
which client's code. Every machine that pulls it acts on it. An earlier design let the profile
carry executable content (hooks, scripts, plugins) behind a separate approval step for code.
That made the profile a path for running code on every teammate's machine, and needed a whole
trust mechanism of its own for executable files.

Teams still need to share plugins, skills and hooks. Claude Code already distributes those
through plugin marketplaces, with its own install and update flow.

## Decision

The profile holds data only. At any commit it may contain just:

- `squadrn.toml`;
- `policies/*.md`;
- `AGENTS.md`;
- `README.md`.

Each must be a plain file with git mode `100644`: no executable bit, no symbolic link, no
submodule, no other path. Anything else makes the profile invalid.

`sqd profile pull` enforces this before anything takes effect:

1. the working tree must be clean;
2. `git fetch`; no new commit means exit 0;
3. the new commit's file list and its `squadrn.toml`, read in memory, are checked against
   every rule; a failure stops with nothing changed;
4. the commit count, authors and full diff are shown;
5. the user approves once (`--yes` without a terminal);
6. `git merge --ff-only`; a merge that cannot fast-forward means rewritten history, which
   squadrn refuses and warns about;
7. the new `trusted_commit` is pinned in `config.toml`; with `require_signed = true`, every
   new commit must carry a valid signature.

Shared plugins are not part of the profile and not part of the core plugin. They go through
the official Claude Code plugin marketplace; project-specific plugins belong to the project's
repository or the team's marketplace.

## Consequences

- The whole trust mechanism for executable code in the profile is gone; the remaining threat,
  a taken-over profile repository routing code to the wrong account, is covered by validation,
  the visible diff, the pinned commit, the refusal of rewritten history and optional
  signatures.
- squadrn has no plugin distribution feature of its own to maintain.
- `profile pull` changes no machine file beyond the clone and the pin; the user runs
  `sqd sync --dry-run` next.
- `init` checks a cloned profile the same way and keeps the clone when it is invalid, so the
  user can fix it.
- ADR 0013 sets the profile validation rules. ADR 0024 adds `profile.unsigned` for a commit
  that fails `git verify-commit`, and `profile status` and `profile path`.

## Status

Accepted, 2026-12-02, recorded from the design spec.
