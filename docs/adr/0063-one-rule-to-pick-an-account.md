# 0063. One rule says which account to use next

## Context

Four places name an account of a pool: the status line's suggestion, the limit notification,
`sqd ps`, and the shim with `pick = "least-used"`. They did not agree.

- **Two rules.** The status line took the lowest 5-hour use (ADR 0039), the others the lower of
  the fuller windows (ADR 0046). With one account at 5% of five hours and 99% of the week, and
  another at 20% and 30%, the status line named the first and the notification the second.
- **An account left alone counted as unknown.** A reading older than five hours was ignored, so
  `least-used` kept an account at 80% rather than one not touched since yesterday, and could take
  an idle account whose week was full before one known to be nearly full.
- **A pick outlived its reason.** In a workspace that picks by itself, following one notification
  (`sqd use acme-2 --continue`) pinned the account until `sqd use --reset`: the automatic picking
  was off without a word.
- **`--continue` found nothing where squadrn picks by itself.** The command in a limit notification,
  `sqd use acme-2 --continue`, looked for the session of the account in use, and that already was the next
  one: `session.no_transcript`, in the one case the command is made for.
- `sqd use` switched to an account at its limit in silence.

## Decision

1. **One ranking**, `usage.Rank` of ADR 0046, for all four: accounts at their limit are out; then by
   the fuller window, lowest first; accounts nothing is known of next; accounts at 90% or more last.
2. **An old reading counts once its 5-hour window has started over.** That window is then 0%, and the
   week is taken as last seen. An old reading whose 5-hour window has not started over still says nothing.
3. **Two thresholds on that ranking:**
   - while the account still works, the status line suggests only one known to be below 90%;
   - once it is at its limit, the notification, `sqd ps` and `--next` name the best one left, known or not.

   The percent in the status line is the one that ranked the account, the fuller window.
4. **`sqd use --next`** switches to the account the notification would name. It works with `--continue`,
   `--pick` and `--json`, not with an account name, `--reset` or `--agent codex`. With no account left it
   changes nothing and stops with `workspace.no_spare_account` (exit 1). With `pick = "least-used"` it goes
   to the account squadrn picks, by dropping the user's pick rather than making one, so the picking stays on.
5. **With `pick = "least-used"`, a `sqd use` pick ends when that account hits its limit.** The
   `notify-limit` hook drops it from `selected.json`; the shim is unchanged. `sqd use` says so:
   `It goes back to picking by itself once {account} hits its limit, or with sqd use --reset.` In a
   workspace without the key the pick stays until the user changes it.
6. **`sqd use <account>` warns** when that account is limited, `{account} is limited until 13:32, so its
   turns may stop`, and switches all the same. `--json` gains `limited` and `limited_until`.

7. **With `pick = "least-used"`, `--continue` carries on the newest session of this folder among the
   accounts of the pool**, by the files' times. Without the key it stays the account in use until now.

## Consequences

- Every suggestion agrees, for the same readings at the same time (INV-1 holds: the order is a function
  of both).
- `least-used` turns to idle accounts sooner. If such an account was used on another machine since,
  this machine cannot know; its status line corrects the reading at the first answer.
- The account with ten minutes to its reset still ranks by what it has used, not by how soon that ends.
- The hook waits up to a second for the state lock. When another command holds it longer the pick stays,
  as before this change.
- Switching stays the user's act (ADR 0039): `--next` picks a name, not a moment.
- Tests: `TestRank`, `TestNotifyLimit_DropsThePickOnlyWhereSquadrnPicks`, `use_next_and_one_rule`,
  `pick_least_used`, `use_continue_least_used`.

## Rejected

- **The shim ignoring a pick whose account is limited.** The pick would come back when the limit ends, and
  `sqd use` on a limited account would say one thing and run another.
- **A time in `selected.json` to compare with the limit.** A new file format for what one deletion does.
- **Refusing to switch to a limited account.** The mark is a guess about the end of the limit, and the user
  may know better.

## Status

Accepted. Changes ADR 0039 (the status line's suggestion) and ADR 0046 (which readings count, how
long a pick lasts).
