# 0037. Agents and hooks run on an approved snapshot of the profile

## Context

ADR 0029 made `trusted_commit` visible but left it advisory. The shim, the launcher and
every hook read `squadrn.toml` from the profile folder as it is (`workspace.Load`), with no
approval check. `sqd sync` only warned when HEAD was not the trusted commit, and the check
compared HEAD alone, so an uncommitted edit raised nothing. `gate-typecheck` runs
`/bin/sh -c <gate.command>` from that file on every Stop, outside the sandbox. A teammate's
commit arriving by a plain `git pull` in the profile folder, or any local edit, therefore took
effect without anyone approving it, including a command that runs on every machine that
shares the profile.

The reverse also hurt: `account add` and `workspace add` append to `squadrn.toml` and leave the
tree dirty, their next steps never mentioned committing, and once the author committed, every
`sync` and `doctor` warned `profile.not_approved` until they ran `profile pull` on their own
change.

## Decision

- **Snapshot.** sync records the approved content of `squadrn.toml` in squadrn's state folder,
  `~/.local/state/squadrn/approved/<key>/squadrn.toml` (mode 0600, folder 0700), with the
  commit it came from in `commit` next to it. `<key>` is the first 16 hex digits of the
  SHA-256 of the profile folder's path, so each profile folder has its own snapshot and
  pointing squadrn at another folder (`profile_dir`, `SQUADRN_PROFILE_DIR`) needs a sync
  before anything runs on it. The file is written last, after `Apply`, so agents never run on
  a profile whose generated files are not written yet; it is written atomically, and a crash
  between the two files leaves an older commit, which `doctor` reports and the next sync
  replaces. `self uninstall` removes it with the rest of the state folder.
- **Runtime reads only the snapshot.** `workspace.Load`, used by the shim, the launcher, every
  hook, `run`, `env`, `which`, `secret`, `account login`/`logout`/`purge`, `account list`/`show`
  and `workspace list`/`show`, reads the snapshot. Without one it fails closed with the new
  `profile.no_snapshot` (exit 1, `Run: sqd sync`), or with `profile.not_found` when there is no
  profile at all, as for a missing or broken profile (ADR 0015); the shim stops even outside
  every workspace, since without the profile it cannot tell. `gate-typecheck` without a
  snapshot runs nothing. `account add` and `workspace add` read the folder
  (`workspace.LoadFolder`), since they add to it.
- **What sync approves.** With a `trusted_commit`, HEAD must be that commit or one before it,
  else `profile.not_approved`, now an error of sync rather than a warning (exit 3 unchanged).
  `squadrn.toml`, `AGENTS.md` and `policies/` must have no uncommitted change, else the new
  `profile.uncommitted` (exit 1; `Run: git -C <dir> commit -a -m 'Update the profile'`, its reason line
  naming `sqd profile pull` as the step after); untracked files do not count, as nothing reads them until they
  are committed. The content is then read from the commit with `git cat-file`, never from the
  folder, and validated with the files of that commit as `profile pull` does; `AGENTS.md`
  comes from the same commit. `--dry-run` applies the same checks.
- **A profile without a trusted commit** (a folder that is not a Git repository, which init
  accepts, or a repository init found with no commit) has nothing to compare. sync itself is
  the approval: it prints the lines of `squadrn.toml` changed since its snapshot (the whole
  file the first time) under `profile.changes`, and asks; with no plan to apply it asks
  `profile.approve_confirm`. `--yes` approves, as for the plan. This works offline.
- **No escape hatch.** There is no flag to sync an unapproved profile. Every case has an
  approving command: `profile pull` for commits (with or without a remote, ADR 0030), a commit
  plus `profile pull` for an edit, `--commit` for the two commands that append. A bypass flag
  would be the line a hostile README or commit message tells people to run.
- **Authors approve once.** `account add` and `workspace add` take `--commit`: before anything
  is appended it checks that the profile is a Git repository (`profile.not_a_repo`, exit 1,
  otherwise), that HEAD is approved and that `squadrn.toml` has no uncommitted change (so the
  commit cannot approve an edit the user did not see); after the append it commits
  `squadrn.toml` alone with the message `Add account <name>` or `Add workspace <name>` (the
  user's Git identity, else the template identity of ADR 0030) and pins the new commit as
  `trusted_commit`. On a terminal without `--yes` and `--commit`, when those checks pass, the
  command offers the commit (`profile.commit_confirm`, default yes: the user has just approved
  the very content). With a remote the next steps start with `git -C <dir> push`; a Git
  profile left uncommitted gets `git -C <dir> commit -m '<message>' -- squadrn.toml` and
  `sqd profile pull` first.
- **init** writes the snapshot of what it just trusted, so the steps it prints (sign-in, sync)
  work before the first sync: the trusted commit's content when HEAD is approved and clean, or,
  without a trusted commit, the folder's file when no snapshot exists yet.
- **profile pull** does not write the snapshot: it pins the commit and prints
  `sqd sync --dry-run`, so the snapshot and the files sync generates from it always change
  together.
- **doctor** keeps one profile-approval warning, the first that applies: `profile.not_approved`,
  then `profile.uncommitted`, then the new `profile.not_synced` (exit 3, `Run: sqd sync`) when
  the snapshot's commit is not HEAD, or, without a trusted commit, when the folder's
  `squadrn.toml` differs from the snapshot. A missing snapshot is the profile failure
  `profile.no_snapshot`.
- **Latency.** The shim reads one file, as before: the snapshot in place of the folder's
  `squadrn.toml`, at a path computed from the profile folder with one hash and no extra read.
  No git runs on the hot path. `TestShim_LatencyBudget` and `make latency` are unchanged.
- **Migration.** Installs of v0.1.0-rc.1 have no snapshot. Their shim and hooks stop with
  `profile.no_snapshot` and `Run: sqd sync`; the next sync writes it from the trusted commit
  without asking again, or, for a profile without one, shows the whole file and asks once.

This supersedes the "Approved profile" item of ADR 0029 where it says sync warns and goes on,
and the part of its context that the shim reads the working tree; `profile pull` approving
local commits (ADR 0029, ADR 0030 addendum) stays as it is and is now the way to approve a
hand-made commit.

## Consequences

- A `git pull` in the profile folder, or an edit by hand or by an agent, changes nothing an
  agent or hook does until someone approves it and runs sync. `INV-11` records this.
- Editing `squadrn.toml` by hand takes three steps (commit, `profile pull`, sync) instead of
  one; `--commit` keeps the two commands that author changes at one approval.
- `account list`/`show` and `workspace list`/`show` describe what agents run on, so an account
  just added shows after the next sync; `account login` of an account just added also needs
  that sync, as the documented order (account, workspace, sync, sign-in) already has it.
- New codes: `profile.no_snapshot`, `profile.uncommitted`, `profile.not_synced`,
  `profile.not_a_repo`. New flag: `--commit` on `account add` and `workspace add`. New
  strings: `profile.changes`, `profile.approve_confirm`, `profile.commit_confirm`,
  `profile.committed`, `profile.commit_account`, `profile.commit_workspace`,
  `help.flag.commit`. Changed text: the reason line of `profile.not_approved`.

## Status

Accepted.
