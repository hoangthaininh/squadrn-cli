# 0030. Profile flow: init never replaces a profile, the template is committed, pull tells divergence from rewrite

## Context

A review of the first-run and sharing flow of the profile found places where squadrn did
something other than what the user asked, or failed with git's raw words:

- `sqd init --profile <url>` with a profile already on the machine printed "Using the profile
  at …" and exited 0, ignoring the URL. The usual case is a user who started from
  `--template` and later made a repository to share it.
- A clone without `squadrn.toml`, such as a new empty repository, failed with a generic
  "could not read …/squadrn.toml"; the clone stayed, so the next run failed with git's
  "already exists".
- `init --template` made a Git repository with no commit, so `trusted_commit` was never
  pinned and `profile status` reported uncommitted changes on a fresh machine.
- After `init --template`, the next step shown was `sqd sync` on a profile with no account.
  Without a terminal and without `--yes`, init did all its work and then failed with exit 2 at
  the PATH question; the `export PATH=…` line it printed had no lead-in.
- `profile pull` with no remote, or with a branch that tracks nothing, passed on git's error.
- An account added and committed on two machines made `profile pull` report
  `profile.history_rewritten`, "can mean the repository was tampered with", for an ordinary
  divergence.
- The template set `[defaults].secret_backend` from the operating system. Nothing reads that
  key: each secret reference names its backend. A value tied to one OS is wrong in a profile
  shared by a Mac and a Linux machine.
- The template's `#:schema` line named the schema on `main`, which may hold rules newer than
  the release that wrote the profile. The schema limited a Codex `plan` to the Claude plans,
  had a `gate.timeout` pattern narrower than Go's durations, and none of the rules between
  keys; its required keys were a hand-written list.
- `policy` took any string, and a workspace with a `codex` account and `agent.tier` but no
  `[tier.codex]` silently passed no model.

## Decision

- **Existing profile.** With `--profile <url>`, a profile already here must come from that
  URL (its tracking remote, `origin` by default, compared without a trailing `/` or `.git`);
  the same URL keeps today's behavior. Without a remote, init stops with `profile.no_remote`,
  whose hint is `git -C <dir> remote add origin <url> && git -C <dir> push -u origin HEAD`.
  With another remote it stops with `profile.other_remote`, whose hint moves the profile
  aside and clones the URL. init does not attach the URL itself: that would need a network
  check that the remote is empty, and a push from init, for a case one hint line covers.
  Both codes are exit 1, like the other `profile.*` codes: the command line was valid.
- **Clone without squadrn.toml.** An empty repository (no commit after the clone) is seeded:
  init writes the template, commits it locally, pins that commit, and prints
  `git -C <dir> push -u origin HEAD` as the first next step. It does not push: a push from
  init could ask for credentials in the middle of setup and is easy to run once read. A
  repository with commits but no `squadrn.toml` is not a profile: init removes what the clone
  made and stops with `profile.no_toml`, so the next run can clone again.
- **Template commit.** The template is committed with the message "Start the profile from the
  squadrn template" and pinned as `trusted_commit`. The commit uses the user's Git identity
  when git has one without guessing (`user.useConfigOnly`, so config or `GIT_AUTHOR_*` /
  `GIT_COMMITTER_*`); otherwise this one commit uses `squadrn <squadrn@localhost>`, passed
  with `-c`, so it never fails on a machine without `user.email` and never records a name
  guessed from the host. Hooks stay off as for every git run; signing follows the user's
  config. A commit init just made from its own template needs no signature under
  `require_signed`, as it carries nothing from outside.
- **init output.** init says where it created the profile. With no account in the profile the
  next step is `sqd account add claude <name> --auth subscription --plan <plan>`, as the
  template's comment says; otherwise the logins and `sqd sync` as before. Without a terminal
  and without `--yes`, init does not fail at the PATH line: the rest is done, so it prints
  `init.path_manual` and the line, exits 0, and changes no startup file. When it asks, the
  line has a lead-in naming the file (`init.path_line`).
- **profile pull.** No remote is `profile.no_remote` with `<git-url>` in the hint. A branch
  that tracks nothing is `profile.no_upstream` with `git -C <dir> push -u <remote> HEAD`. When
  the upstream cannot be fast-forwarded to but still contains `trusted_commit`, both sides
  only added commits after the approved one: `profile.diverged` suggests
  `git -C <dir> pull --rebase`, then `sqd profile pull`, which reviews every commit since the
  trusted one, the remote's and the rebased local ones, before pinning. Only an upstream that
  lost the trusted commit, or a machine with none pinned, is `profile.history_rewritten`.
- **Template content.** No `[defaults]` table. Comments say that `account add` and
  `workspace add` append to the file, how to review and commit, how to add a remote and push
  (with `git -C "$(sqd profile path)"`, which works on every machine), and what other
  machines run. `secret_backend` stays a valid key so existing profiles load; it has no
  default any more and is documented as reserved. The OS detection that filled it is gone.
- **Schema.** The `#:schema` line names `v<version>` for a release build (a version such as
  `1.2.3` or `1.2.3-rc.1`) and `main` for any other build. The schema keeps `main` as its
  `$id`. A Codex `plan` is free text; an `allOf` of `if`/`then` rules says that a Claude
  account needs a plan from the list, `api-key` needs `secret`, any other auth takes none,
  and Claude with `wif` needs plan `api`. Tier tables require `fast`, `balanced` and `deep`.
  `gate.timeout` has a description instead of a pattern. Required keys come from asking the
  decoder which keys it reports missing in an empty table, so they cannot drift.
- **policy.** `policy` must match `^policies/[^/]+\.md$`, one of the files a profile may hold.
  Where the files of a commit are known (`init`, `profile pull`), the commit must hold it.
  `Load` (the shim, `sync`) checks only the form: a missing text file should not stop an agent
  from starting, and the commit check already ran when the profile was trusted.
- **Codex tier.** A workspace with a `codex` account and `agent.tier` needs `[tier.codex]`;
  without it the profile is invalid (`profile.problem.no_codex_tier`), like a Claude plan
  without its tier table.

## Consequences

- New codes, each with a troubleshooting entry: `profile.no_remote`, `profile.other_remote`,
  `profile.no_upstream`, `profile.diverged`, `profile.no_toml`. New strings: `init.path_line`,
  `init.template_created`, `init.seeded`, `init.commit_message`,
  `profile.problem.policy_path`, `profile.problem.policy_missing`,
  `profile.problem.no_codex_tier`.
- Scripts that ran `sqd init` without `--yes` and without a terminal now succeed and must add
  the PATH line themselves, as the output says.
- A profile with a `policy` outside `policies/*.md`, or a Codex workspace with a tier and no
  `[tier.codex]`, stops loading until it is fixed; a policy file missing from a commit stops
  `init` and `profile pull`.
- Profiles made by `init --template` before this change have no commit; their first commit is
  the user's, and `init` pins it on its next run as before.
- The URLs in the hints are redacted like every printed URL; a URL with a token must be typed
  back in by hand.

## Status

Accepted.

## Addendum: approving commits without a remote

A profile started with `sqd init --template` and never pushed has no remote. A commit made
in it made `sqd doctor` report `profile.not_approved`, whose hint `sqd profile pull` then
failed with `profile.no_remote`. `profile pull` now skips the fetch when there is no remote
and approves the commits made on this machine, with the same diff and question as with a
remote. `profile.no_remote` remains for a profile with no remote and nothing to approve.

## Addendum: approval gates what runs

ADR 0037 makes the approval this record and ADR 0029 describe binding: sync refuses a HEAD
that is not approved and uncommitted profile changes, agents and hooks read a snapshot of the
approved content, and `account add` and `workspace add --commit` commit and pin the change
they append, so the author does not approve it again with `profile pull`.
