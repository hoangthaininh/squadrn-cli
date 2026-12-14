# 0044. A short first run and a tidier command surface

## Context

A walk through squadrn as a new user, alone and without a team profile, took eleven steps
from install to a first session:

1. `sqd init --template`, then open a new shell.
2. `sqd account add claude work --auth subscription --plan max`. Both flags are required,
   although nearly everyone signs in with a subscription, and the plan is something the
   user may not know: Claude Code does not report it, and the account may not be signed in
   yet.
3. `git -C ~/.config/squadrn/profile commit ...` and `sqd profile pull`, which approves a
   commit the user just made.
4. `sqd workspace add acme --dir <full path> --claude work`.
5. The same commit and pull again.
6. `sqd sync`, `sqd account login work`, and `cd acme && claude`.

On a terminal, the commit was offered after each append. A script with `--yes` got the raw
git commands as next steps, and `--commit` went unmentioned.

The approval exists so that a teammate cannot push configuration onto your machine. A profile
with no remote holds only what `sqd` wrote at its user's request, after showing it, so
approving it again added nothing.

The command surface had smaller problems:

- `usage` and `use` sit side by side and are two letters apart.
- `env` repeats part of `which`.
- `sqd` with no argument printed the help even on a machine already set up.

## Decision

### Phase A: the first run

- **Guided init.** On a terminal, without `--yes` or `--json`, `sqd init` asks one question
  at a time, and Enter takes the default:
  1. If the profile has no account: add a Claude account. It asks only for the name
     (default `personal`).
  2. If the profile has exactly one Claude account, and the current folder is not home, not
     the filesystem root, and not already in a workspace: use this folder as a workspace,
     named after the folder.
  3. Run `sync`, which still shows its plan and asks.
  4. Offer `account login` for each account that sync found signed out.

  Each step runs the ordinary command. Answering no stops the guide and prints the commands
  that remain. The "open a new shell" line moves to just before the final `Next:`.
  `--yes` keeps init a script. On a machine already set up (an existing profile with
  accounts and workspaces), init runs no guide and its only next step is `sqd doctor`.
- **Defaults.**
  - `account add --auth` defaults to `subscription`.
  - `plan` becomes optional for a Claude account, in the profile and in `account add`. The
    plan only chose a `[tier.claude.<plan>]` table of models. `claude auth status` has no
    plan field (CLI reference, "CLI commands"), and Claude Code's default model is Opus on
    every plan (Model configuration, "`default` model setting"). A Claude account with no
    plan maps the tiers to the aliases `fast = haiku`, `balanced = sonnet`, `deep = opus`,
    with no table. A plan, when given, works as before. `plan = "api"` still marks a Claude
    Console account, and `auth = "wif"` still needs it.
  - The tier table that `account add` appends for `pro` now has `deep = "opus"`, like every
    other plan, instead of Sonnet.
  - `workspace add --dir` defaults to the current folder.
  - With neither `--claude` nor `--codex`, `workspace add` uses the profile's Claude account
    when there is exactly one.
- **Commits.**
  - `account add` and `workspace add` commit their table without asking when the profile
    has no remote.
  - With a remote, they ask as before. `--yes` does not answer that question: a commit
    to a shared profile, which teammates will pull, is made only on purpose, with
    `--commit` or a "yes" typed at the terminal.
  - Nothing is committed when the profile has a change nobody committed, or a HEAD nobody
    approved. A commit would approve those unseen.
- **Sync and hand edits.** On a terminal, without `--yes`, and for a profile with no remote,
  `sync` handles uncommitted hand edits instead of stopping with `profile.uncommitted`:
  1. It shows the diff against HEAD.
  2. It asks `Commit these changes and approve them?`. The default is no.
  3. If the user agrees, it commits the tracked profile files, pins the commit and goes on.

  A shared profile, `--yes` and scripts keep the error.

The new flow, alone: `sqd init`, a few Enters, then a new shell and `claude`. A script runs
`init --template --yes`, `account add claude <name> --yes`,
`workspace add <name> --yes` and `sync --yes`, with no git command.

### Phase B: the command surface

- `sqd` with no argument, on a machine with a profile, prints where the current folder
  stands, then one next command:
  - which account each agent runs with here, or that the folder belongs to no workspace;
  - `sqd sync` when the profile folder has accounts or workspaces that sync has not applied
    yet;
  - otherwise `sqd account add`, `sqd workspace add` or the agent to start.

  `sqd --help` still prints the help, and so does `sqd` on a machine without a profile,
  where every command starts with `sqd init`.
- `env` is hidden from the help and keeps working. `which` already shows the variables the
  shim sets, and `env` remains the form to `eval` in a shell.

## Rejected

- **Renaming `usage` to `limits`.** The names `usage` and `use` sit close together, but
  `usage` says what the command shows, and a rename would cost every script and habit for a
  small gain.
- **A separate `sqd quickstart` command.** It would be a second way in beside `init`, which a
  new user already runs first. One guided `init` is easier to find.
- **Dropping approval for local profiles altogether.** A hand edit, or a process editing the
  file, is still shown and asked about. Only what `sqd` itself appended after showing it is
  committed without a question.
- **Making `--yes` commit hand edits in `sync`.** Nobody would see them.
- **Making `--yes` commit appends to a shared profile.** It was the first version of this
  decision. A CI job or script with `--yes` would then commit to its clone of the team's
  profile with nobody reading the change.

## Consequences

- A new user reaches a first session by answering questions, without learning the
  commit-and-approve model first. Teams keep it unchanged.
- Scripts that pass `--yes` to `account add` or `workspace add` on a remote profile still
  get the git steps, as before; they add `--commit` to commit.
- `missing --auth`, `missing --dir` and `missing --plan` no longer occur.
- Existing profiles stay valid. A profile written for this release, with an account
  without a plan, is refused by an older `sqd`.
- Claude Code's Error reference still lists "Claude Opus is not available with the Claude
  Pro plan". If a Pro account meets it, its owner sets `plan = "pro"` and edits the tier
  table.
- `workspace add` without an account flag succeeds when there is one Claude account.

## Status

Accepted. Phase A shipped first, phase B after it.
