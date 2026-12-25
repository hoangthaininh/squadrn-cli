# 0060. Warn about the advisor before Claude Code turns it off

## Context

`agent.advisor` of a workspace becomes `advisorModel` in the settings the shim loads. Claude Code
deprecated the advisor and turns it off (Claude Code docs, "Escalate hard decisions with the
advisor tool", and Settings reference, `advisorModel`):

- January 5, 2027 UTC for Claude subscriptions and Console accounts;
- January 20, 2027 UTC for Enterprise organizations billed through AWS Marketplace, for Claude
  Platform on AWS and for Claude Models on Google Cloud (Anthropic managed).

`CLAUDE_CODE_ENABLE_DEPRECATED_ADVISOR=1` keeps it, from v2.1.353. The docs recommend one strong
main model instead. Without a word from squadrn, a profile would go on setting a key that does
nothing.

## Decision

- **`workspace.advisor_deprecated`**, exit 3 from doctor:

  ```
  warning: workspace "acme" sets an advisor, which Claude Code turns off from January 5, 2027
    Sessions then run without it; the Claude Code docs recommend one strong model for the session instead.
    Remove advisor from [workspace.acme.agent] in squadrn.toml, then run sqd sync.
  ```

  - `sqd doctor` reports it as a warning of the workspace.
  - `sqd sync` prints it on each run, for the workspaces in its scope, and goes on: its exit code,
    plan and `--json` do not change.
- It is given for a workspace that sets `advisor` and has a Claude account, unless
  `CLAUDE_CODE_ENABLE_DEPRECATED_ADVISOR` is `1` in the environment: that user has decided.
- **The key stays valid and is still written.** It works until the dates above, and after them for
  those who keep the advisor.

## Consequences

- `sqd doctor` exits 3 for such a workspace until the key goes or the variable is set.
- squadrn names the first date only: it cannot tell which billing an account has.
- The variable set only in a settings file's `env` is not seen, so the warning stays there.
- The key itself goes in a later release, with an ADR of its own, once Claude Code drops the setting.
- Tests: `TestAdvisorProblem`, `advisor_deprecated_warns`.

## Rejected

- **Setting the variable for the user.** It would keep a deprecated, billed feature on without
  being asked, against the advice of the docs.
- **Refusing the key now.** A profile that worked would stop every agent in the workspace over a
  setting that still does what it says.
- **An info line.** It would be easy to miss, and the user can fix it.

## Status

Accepted.
