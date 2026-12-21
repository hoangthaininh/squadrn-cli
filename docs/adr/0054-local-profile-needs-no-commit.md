# 0054. A profile kept only on this machine needs no commit

## Context

ADR 0037 made sync apply only approved content and stop with `profile.uncommitted` on any
uncommitted change. ADR 0044 softened that for a profile with no remote: `account add` and
`workspace add` commit their table themselves, and sync on a terminal offers to commit a hand
edit. Both still run `git commit` in the profile folder (`~/.config/squadrn/profile`).

That commit fails on a common setup. People who keep their Git identity and signing key per
folder (an `includeIf "gitdir:..."` per project, `user.useConfigOnly = true`,
`commit.gpgsign = true` with an SSH key chosen per folder) have no identity and no signing key
in squadrn's profile folder: the template identity of ADR 0030 answers the first, but nothing
answers the second, so `git commit` stops with "either user.signingkey or
gpg.ssh.defaultKeyCommand needs to be configured". The user is then stuck behind a commit
squadrn requires but cannot make, for a file only they edit.

For a profile with no remote, the commit adds nothing to the approval. The threat ADR 0037
closes is content nobody looked at reaching agents: a teammate's commit arriving by a plain
`git pull`, or an edit made behind the user's back. Without a remote there is no teammate's
commit, and a profile folder outside Git already has a complete approval without commits:
sync shows the lines of `squadrn.toml` changed since the last snapshot and asks.

## Decision

- **sync.** With a trusted commit and HEAD approved, uncommitted changes to `squadrn.toml`,
  `AGENTS.md` or `policies/` stop sync with `profile.uncommitted` only when the profile has a
  remote. Without one, sync takes the folder as it is, exactly as for a profile without a
  trusted commit: it prints the lines changed since the snapshot under `profile.changes` and
  asks the plan's question, or `profile.approve_confirm` when the plan is empty; `--yes`
  approves, as it does for a folder outside Git. The snapshot records no commit, so a later
  clean folder (committed and approved, or the edit reverted) is reported as not synced until
  sync runs.
- **HEAD still needs its approval.** A commit made by hand in a profile with no remote still
  stops sync with `profile.not_approved` until `profile pull` approves it (ADR 0030): only
  uncommitted changes are taken from the folder.
- **account add and workspace add** no longer commit to a profile with no remote unless
  `--commit` is passed; their next step is the next command, never a git command. `--commit`
  keeps its checks (ADR 0037), so it still refuses to approve an edit unseen.
- **doctor.** For a profile with no remote, uncommitted changes are not a problem by
  themselves; doctor reports `profile.not_synced` when the folder's `squadrn.toml` differs from
  the snapshot.
- **init --template** still commits the template, but when git cannot (no identity, or a
  signing key it requires and the profile folder has none of), it leaves the template
  uncommitted, says so (`init.template_uncommitted`) and goes on: the profile starts as a
  repository with no commit, which has no trusted commit (ADR 0037). A template seeded into an
  empty shared repository (`init --profile <url>`) must still be committed, for the user to
  push, and stops on the error as before.
- The offer to commit from sync (ADR 0044) goes, with its strings
  `profile.uncommitted_changes`, `profile.commit_changes_confirm` and `profile.commit_update`.

A profile shared through a remote keeps every rule of ADR 0037.

## Consequences

- Editing a local profile by hand takes one step, `sqd sync`, and neither `init --template`
  nor sync needs a Git identity or signing in the profile folder.
- A local profile's history no longer records each `account add` and `workspace add`; people
  who want that history pass `--commit` or commit by hand and run `profile pull`.
- Adding a remote to a profile with uncommitted changes makes sync stop with
  `profile.uncommitted` until they are committed and approved, as for any shared profile.
- `AGENTS.md` and `policies/` changes of a local profile are compared with the snapshot only
  through the plan, as for a folder outside Git: doctor's `profile.not_synced` looks at
  `squadrn.toml`.
- Observable changes: sync output and exit code for an uncommitted local profile, the output
  of `account add` and `workspace add` without `--commit`, three strings removed from the
  catalog. Tests: `first_run_defaults`, `account_add_commit_approves`,
  `TestInitGuide_TemplateToFirstSession`, `TestSync_ApprovesALocalEditWithoutCommit`.

## Rejected

- **Committing with `-c commit.gpgsign=false`.** It works around one setup by overriding a
  signing policy the user chose, and still needs an identity; the commit itself is what adds
  nothing to a local profile.
- **Never committing the template.** A profile with no commit at all breaks the sharing steps
  (`push -u origin HEAD` has nothing to push) on every machine, to help the ones where the
  commit fails.
- **Ignoring the trusted commit for a profile with no remote.** It would also accept commits
  nobody approved; this ADR keeps that check and only stops asking for a commit.
- **A flag to skip the check.** ADR 0037 rejected it: a bypass flag is the line a hostile
  README tells people to run.

## Status

Accepted.
