# 0086. Accounts that Claude Code refuses are not offered

## Context

**An account that is refused looks like any other.** When an organization's plan ends or a person loses the seat, every
session on the account stops at its first turn. `sqd use`, `sqd usage` and `sqd start` go on offering it, and with
`pick = "least-used"` the shim goes on picking it: an account nobody can use is the least used one.
`sqd doctor` checks the sign-in, which is fine.

Claude Code tells a hook why a turn failed. `StopFailure` has an `error` of `oauth_org_not_allowed`, `account_on_hold`,
`billing_error`, `authentication_failed`, `rate_limit` and others ([Hooks](https://code.claude.com/docs/en/hooks.md),
"StopFailure input"). squadrn keeps only that the session `failed`.

**A busy server looks like a limit.** A 429 that Claude Code itself calls "not your usage limit" comes as `rate_limit`, the same as a real
limit. squadrn then marks the account limited until the next reset of a window that is far from full.

Both were tried on 2027-01-02 with a stand-in for the server and real Claude Code.

## Decision

### Accounts that Claude Code refuses

- On `oauth_org_not_allowed`, `account_on_hold`, `billing_error` and `authentication_failed`, the hook records for the account
  which of them it was, and when. It never stores the text of the error.
- `sqd use`, `sqd usage`, `sqd start` and the status line say so where they say that an account is limited, and `--json` of `use` and
  `usage` has `refused: {"reason", "since"}`, else `null`:

  | `error` | Text |
  | --- | --- |
  | `oauth_org_not_allowed` | `refused: plan ended or no seat` |
  | `account_on_hold` | `refused: account on hold` |
  | `billing_error` | `refused: billing` |
  | `authentication_failed` | `refused: sign-in` |

- **A refused account is never offered** by `sqd start`, `sqd use --next`, the status line or the notification of a limit, nor
  picked by `pick = "least-used"`, while another one is left. Naming it still works, `sqd use <account>` with a warning. In a workspace
  that picks by itself, a pick of the user's for it goes, as at a limit (ADR 0063).
- **It ends** with the next turn that succeeds on the account, or with `sqd account login` or `sqd account token` for it.
- `sqd doctor` warns with two new codes: `auth.sign_in_refused` for `authentication_failed`, fixed by `sqd account login <name>` or
  `sqd account token <name>`, and `auth.refused` for the others, where only whoever pays for the account can help.

### A busy server is not a limit

On `rate_limit`, an account whose reading has every window below 90% is not marked limited. The notification says that the server is busy
and suggests no other account, and `sqd ps` shows the session as `failed`, not `limited`. The reading must be at most 30 minutes old: an
older one may miss what other machines used since. Without one the mark is made as before.

## Consequences

- squadrn learns of a refusal from a session that failed, so the first one still fails. It sends nothing to find out sooner.
- A seat that is given back is seen once someone uses the account by name. Until then it stays out of the offers.
- A workspace with `pick = "manual"` keeps its account also when that is refused: nothing changes account by itself there.
- Codex sessions have no such errors here, so nothing changes for them.

## Rejected

- **Changing account by itself.** An account is somebody's seat or contract: it changes when a person says so, or through `pick`, which
  they turned on.
- **Forgetting a refusal after a day.** With `least-used`, each morning would start with a session that fails.
- **Telling a busy server from a limit by the text of the error.** The text is not documented.

## Status

Accepted. Adds to ADR 0046, ADR 0047 and ADR 0063.
