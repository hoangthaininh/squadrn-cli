# 0084. The account list says whose each account is

## Context

With several accounts named after their use, such as `acme-spare-2`, nothing but memory says who signed in to which.
`sqd account list` showed `subscription` or `oauth-token` and a folder. The email was in `sqd account show` only, one account
at a time: ADR 0064 kept it out of the list, since a list is what people paste into a chat.

`claude auth status` says the email of a claude.ai sign-in. For a token of `claude setup-token` it names nobody, also when
it gets the real token (`docs/verification.md`). The profile has a place for it: `identity`, which a sign-in is checked
against.

## Decision

- **`sqd account list` and `sqd account list --status` have an EMAIL column.** It is what the agent says, or else the
  `identity` of the profile. A subscription account that is signed out says `signed out` there without `--status` too.
- **The DIR column is gone.** The folders made the table about 130 columns wide and it broke on most terminals; with the
  email instead it is about 70. `sqd account show <name>` has the folder, and says when it is the user's own `~/.claude`, and
  `--json` has it as `config_dir`, as before.
- **Without `--status` only Claude subscription accounts are asked,** in parallel, and the list takes about 0.1 s for six. No
  other agent or kind of sign-in says an email. `--json` without `--status` asks nobody, as before, and has `identity`.
- **For a token without `identity` the list says so** in a line below it: Claude Code does not say whose a token is, and
  `identity = "<email>"` on the account shows it. squadrn does not guess from a login that is left in the folder: the token
  may be somebody else's.
- **`--json` with `--status` has `email` and `organization`** in `status`, as `account show` has.
- **The warning about another identity names both emails** in the list too, as in `account show`.

## Consequences

- A script that cut the folder out of the table breaks; `--json` is for scripts and keeps it.
- The list holds email addresses now. Who shares one sees them in it.
- `identity` of a token account is what somebody wrote there. Nothing checks it, and `--status` still says `not checked`.
- It amends ADR 0064.

## Rejected

- **A masked email,** such as `d***@acme.com`. Accounts of one company then look alike.
- **A flag for the emails.** The question comes up when the list is open, and nobody knows the flag then.
- **Asking the service with the token.** squadrn makes no request with a subscription's token (AGENTS.md).

## Status

Accepted.
