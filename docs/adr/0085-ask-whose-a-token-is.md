# 0085. Ask whose a token is

## Context

Claude Code does not say whose a token of `claude setup-token` is, so `sqd account list` shows the `identity` of the profile
(ADR 0084). Setting it meant editing `squadrn.toml` by hand, for each account, after `sqd account token` had changed the same
table. The moment the token is made is when its owner knows.

## Decision

- **`sqd account token <name>` asks on a terminal,** after the last day, when it stored a new token or the account has no
  `identity`:

  ```text
  Whose Claude account is it (Enter for dev@acme.com, - to leave it out)?
  ```

  What Enter takes is the `identity` of the profile, or else the email of the claude.ai login that the account's folder still
  has. With neither, Enter leaves it out. The answer goes into the change of the profile that is shown and confirmed next.
- **`--identity <email>`** answers ahead. Without `--secret` and `--expires`, for an account that has a token already, it
  changes only that: the token is not read or replaced, so its store may be locked.
- **The line under `sqd account list`** names that command.

## Consequences

- Nothing checks the answer, as before. The login in the folder is a guess, which is why it is offered and not taken.
- An `identity` in a shared profile is an email in its repository. `-` leaves it out.

## Rejected

- **Taking the email of the old login without asking.** The token may be made in a browser signed in as somebody else.
- **`sqd account set <name> identity=...`.** One key is no reason for a second way to edit the profile.

## Status

Accepted.
