# 0045. The plan and the accounts, as a real machine shows them

## Context

A test on a real machine (macOS, Claude Code 2.1.346, two signed-in claude.ai accounts in
one workspace pool) found three gaps:

- `claude auth status` reports `"subscriptionType": "team"` for a claude.ai sign-in. The
  CLI reference names no such field, so ADR 0044 assumed that squadrn could not know the plan
  and made `plan` optional. The plan can be known, but only after sign-in.
- `workspace add` with two Claude accounts and no `--claude` said `missing --claude or
  --codex`, without naming the accounts to choose from.
- Two account folders of accounts removed from the profile were still on disk. `doctor` said
  nothing, and `self uninstall` reported that it would stop the sessions of four accounts
  for a profile of two.

## Decision

- **The plan of the sign-in.** `doctor` reads `subscriptionType` from `claude auth status`.
  It uses the field only for a `claude.ai` sign-in and only for a plan in the profile's
  list. The account's ok line names the plan (`…, team plan`). If the profile gives another
  `plan`, the new code `auth.plan_mismatch` warns (exit 3), because the plan picks the tier
  table. An account with no `plan`, or with `plan = "api"`, is never compared. The field is
  undocumented, so a missing or unknown value changes nothing. `plan` stays optional.
- **Choosing the account in `workspace add`.** When neither `--claude` nor `--codex` is given
  and the profile has several Claude accounts, the command asks on a terminal (without
  `--yes`): `Claude account for the workspace (a, b):`. It asks again after a name that is
  not one of them, and Enter gives up with the usage error. In a script, the usage error
  names the accounts: `pick one with --claude: a, b`.
- **Unused account folders.** `doctor` adds an info line naming the account folders the
  profile no longer has, with `sqd account purge <name>`. This is not a problem: the folders
  hold a sign-in and history that the user may want.

## Consequences

- A team account recorded as `plan = "max"` by mistake now shows up in `doctor`.
- `docscheck` cannot track `subscriptionType`, since no documentation page has it. If Claude
  Code drops or renames it, the plan is simply not shown.
- The plan is still never written into the profile for the user. The profile holds what the
  team decided. A sign-in is one machine's fact.

## Status

Accepted.
