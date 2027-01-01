# 0064. account show and account list --status say how an account is signed in

## Context

`sqd account list` and `sqd account show` print what the profile says about an account. How it is really
signed in (a subscription, an API key, nothing at all) was only in `sqd doctor`, among every other check.
An account declared `subscription` and signed in with an API key looked right in both commands.

`claude auth status` and `codex login status` tell, without spending tokens and without squadrn reading a
credential (CLI reference; ADR 0020, ADR 0045). doctor and sync already ask them.

Two smaller faults sat next to it. squadrn called every OAuth token a claude.ai subscription. And right
after `sqd account add`, `sqd account show <name>` said `unknown account`, since commands read the approved
copy of the profile (ADR 0037) and that comes with the next sync.

## Decision

- **`sqd account show <name>`** asks the agent and adds three rows, `login`, `email` and `organization`:
  `login  claude.ai subscription, team plan, until 2027-01-18`. When the sign-in is not what the profile
  says it warns as doctor does (`auth.mismatch`, `auth.signed_out`, `auth.identity_mismatch`) and exits 0.
- **`sqd account list --status`** prints `NAME AGENT SIGNED IN WITH PLAN EXPIRES`, and warns about accounts
  signed in another way than the profile says. Without the flag nothing is asked and nothing changes.
- **What is told apart:** claude.ai subscription, OAuth token, API key, API key (apiKeyHelper), cloud
  provider, Workload Identity Federation, ChatGPT, signed out. `unknown` stands for an agent that is missing
  or gives no readable answer in two seconds, and for an account that signs in from CI.
- **`--json`** gains `status` in both: `{state, method, plan, expires_at}`, `state` being `signed_in`,
  `signed_out` or `unknown` and `method` the agent's own word. `account show` adds `email` and `organization`.
- **Email and organization appear in `account show` only.** A list is what people paste into a chat,
  so its warning about another identity than the profile's names no address and points to `account show`.
- **An OAuth token is called that** in doctor, login and these commands. It still matches
  `auth = "subscription"`.
- **`account.not_synced`** (exit 1, `Run: sqd sync`) replaces `unknown account` for an account that is in the
  profile folder and not in the approved copy, for `account show`, `login` and `logout`.

## Consequences

- `account show` starts the agent, about 0.15 s on a laptop, over the 150 ms the spec gives commands that only
  read. A list of accounts asks them in parallel.
- The plan comes from `subscriptionType`, which the docs do not list; without it the column is empty.
- Codex does not say the plan, the email or the end of its login.
- How an account is billed is not shown: a subscription can bill by use, and the agents do not say.
- Tests: `account_shows_sign_in`, `TestSignInLabel`.

## Rejected

- **Asking in `account list` by default.** Scripts and Tab completion habits expect it at once, and offline.
- **Reading the agents' credential files.** Never (AGENTS.md).

## Status

Accepted. ADR 0084 puts the email in the list.
