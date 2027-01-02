# 0083. Start a session with a name, and no team of roles

## Context

ADR 0082 lets sessions on several accounts find each other. Opening one takes a long command, and the account and the name
each time:

```sh
sqd run claude --account acme-claude-2 -- --name backend --worktree backend
```

The first draft of this ADR went further: a team of roles, such as an architect, engineers and QA, asked for once, and
started by a lead session when a request needs them. That is measured here before it is built.

One task, a Python package of five files with a page of exact rules, was built three ways in an empty repository and
checked with 58 tests that Claude did not see. Claude Code 2.1.352, 2027-01-02, one account; means, and how many times the
first row:

| Model | Way | Runs | Tests passed | Cost at API prices | Time |
| --- | --- | --- | --- | --- | --- |
| Sonnet 5.5 | One session | 3 | 58, 58, 58 | $0.21 | 77 s |
| | The same, then one independent reviewer | 3 | 58, 58, 58 | $0.36 (1.7) | 113 s (1.5) |
| | A lead with architect, backend, frontend and QA | 3 | 58, 58, 58 | $0.89 (4.2) | 306 s (4.0) |
| Haiku 5.5 | One session | 3 | 58, 57, 58 | $0.04 | 212 s |
| | The same, then one independent reviewer | 2 | 58, 57 | $0.06 (1.6) | 299 s (1.4) |
| | A lead with architect, backend, frontend and QA | 2 | 57, 58 | $0.12 (3.1) | 656 s (3.1) |

The team cost three to four times as much, and took as much longer, for the same result. What others found agrees:

- Anthropic, "Multi-agent systems: When to use them": a split by role (planner, implementer, tester) loses context at each
  handoff; split by what can be worked on apart. Several agents use 3 to 10 times the tokens.
- Cloudflare, "Orchestrating AI Code Review at scale" and "Cutting our inference bill by 68%": several agents pay off on one
  finished change, each looking at it once, and a small change gets fewer. The savings came from a prompt prefix that
  stays the same, fewer calls, and tools taken away.

**What this does not show.** The task is small and its rules are complete, so one session was nearly perfect and no way
could do better. The roles were subagents of one session, not sessions of their own. Work of many hours, and several
changes that do not touch each other, were not tried.

## Decision

### One session is the way to work

squadrn has no roles, and starts no session at Claude's request. The docs say what to use when, in this order:

1. **One session, with its subagents,** for a request. Claude Code does this by itself.
2. **`/code-review` of Claude Code** for a change that is large or touches sign-in, money or data.
3. **A second named session** for work that stands by itself, with other files and its own way to tell that it is done.

### `sqd start`

```sh
sqd start payments-api
```

- **It opens Claude Code in this terminal as a named session** of the workspace, in a git worktree of that name when the
  folder is in a repository. It is `sqd run claude --account <account> -- --name <name> --worktree <name>`.
- **The name says what is worked on,** like the name of a branch: `payments-api`, `fix-login-timeout`. Lower case, digits and
  hyphens. Another session finds it by that name, so "ask payments-api" works.
- **What is not given is asked,** on a terminal, and Enter takes what is offered:

  ```text
  What is this session for? A short name, such as payments-api: fix-login-timeout
  ACCOUNT        5H   7D   STATE
  acme-claude    41%  35%  in use, session open
  acme-claude-2  5%   10%  -
  Account (Enter for acme-claude-2):
  ```

  The account offered is the one in use, while it has no session open in this workspace and has room: less than 90% used, or
  nothing known. Otherwise it is the first such account in the order of ADR 0063, the least used first. With none free, it is
  the one in use if that has room, else the one with the most room. (v0.10.0 showed no usage, and offered the account in use
  also when it had none left.)
  With one account there is no question. `--account` and `--no-worktree` answer ahead.
- **A name that is open already** is refused, with the account and folder it is open in.
- Without a terminal the name is required, and the account is the one in use.
- In a workspace without `cross_session` it works too, and says once that other sessions cannot reach this one.
- **Claude Code makes the worktree,** in `.claude/worktrees` of the repository, from the default branch of the remote, and
  asks at the end whether to keep it. squadrn writes nothing there.

`sqd ps --peers` stays as it is in ADR 0082. With no session to list, its `Next:` is now `sqd start <name>`.

The test above is kept in `scripts/ways-of-working`, to run again before squadrn gets a feature that adds agents.

## Consequences

- Nothing runs, and no account spends, that a person did not open. Trust of a folder and a locked `pass` are asked about
  while somebody is at the terminal.
- No MCP server, no exception to the sandbox, no new profile key. An older squadrn reads the same profile.
- A person opens each further session. That is one short command, for work that is worth a session.

## Rejected

- **A team of roles.** See the numbers. It also has a background session commit, and push to the remote, without asking
  (Agent view, "How file edits are isolated"), on a client's repository.
- **Starting a session at Claude's request,** now. It works: a tool from an MCP server can start `claude --bg` on another
  account, which reports back by address. But each account has to be trusted in each repository by a person, a locked `pass`
  stops it, and Claude would choose which account spends. It is worth another look when a test on independent pieces of a
  large change shows a better result, or the same one in clearly less time.
- **The same as a shell command.** It has to run outside the sandbox, and its output can then be written over any file
  without a question.
- **A reviewer of squadrn's own.** `/code-review` is there (spec, "Subagent và skill").
- **Names of roles or of a theme.** `backend` says nothing when two sessions work on the backend; `falcon` never does.

## Status

Accepted.
