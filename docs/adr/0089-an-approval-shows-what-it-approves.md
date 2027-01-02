# 0089. An approval shows what it approves, to a person

## Context

Nothing of a profile takes effect until someone approves it (ADR 0037, INV-11). That matters because a profile can do more than name
accounts: `gate.command` runs outside the sandbox whenever Claude stops, `allow` answers permission questions, `trust_repos` lets
repositories run their hooks. Three ways to approve fall short.

1. **`sqd profile pull` can approve a commit it does not show.** After a force push, someone who follows our own advice and resets to
   the remote has a HEAD nobody approved. When the remote then gets one more commit, `pull` starts its list and its diff at that HEAD.
   With `require_signed`, only the newest commit is checked as well.
2. **`sqd init --profile <url>` trusts a clone** and says nothing of what it lets agents do, except a lowered `safety` and
   `trust_repos`.
3. **Claude can approve for its user.** `sqd sync --yes` and `sqd profile pull --yes` are commands like any other, and the error of
   `sqd sync` without a terminal even names the first.

Tried on 2027-01-02 on Linux, with Claude Code 2.1.358 and a stand-in for the model for the last three:

| Tried | Result |
| --- | --- |
| A force push that adds a gate, a reset, one more commit, `sqd profile pull` | shows the last commit only; the gate then ran |
| The same, with the list and the diff starting at the trusted commit | both commits and the gate are shown |
| `sqd sync --yes` by Claude in the sandbox, a gate just added to the profile | fails: the sandbox lets it write nothing of squadrn's |
| The same outside the sandbox, where a rule or auto mode's classifier lets it through | approved, with nobody asked |
| A command the user types after `!` in a session | has the same variables as Claude's own, and no hook sees it |

## Decision

### What a profile lets agents do is said in words

`sqd init --profile`, `sqd profile pull` and `sqd sync` end what they show with the lines that matter, for what is new or changed
since the last approval. A long diff no longer hides them:

```text
This lets agents do more:
  acme    runs "pnpm typecheck" when an agent stops, outside the sandbox
  acme    allows Bash(pnpm db:status *) without asking
  acme    reaches github.com from the sandbox
  globex  runs claude on personal-claude instead of globex-claude
  globex  goes from full to basic safety
```

The same list names `trust_repos`, `cross_session` and `code_mode`. It replaces the warnings for `safety` and `trust_repos`. Nothing is
printed when there is nothing to name.

### `profile pull` shows everything since the last approval

- The commits and the diff start at the trusted commit whenever the clone has it, also when history was rewritten.
- Without it, as after Git dropped it, they start at nothing: the whole profile is shown as new.
- HEAD is never the start unless it is approved. Every commit in the list has its signature checked when `require_signed` is set.

### `init --profile` asks

On a terminal, after the clone: the list above, then `Use this profile? [y/N]`. No leaves the clone where it is, trusted by nobody,
with the command to look at it. With `--yes`, or without a terminal, the list is printed and the profile is used: whoever typed the URL
in a script chose it.

### A person approves, also when Claude runs the command

`guard-bash` answers "ask" (ADR 0088) when Claude runs a command that would approve something:

- `sqd sync` with `--yes`, when the profile differs from what was approved;
- `sqd profile pull` with `--yes`, and `sqd init` with `--profile` and `--yes`;
- any `sqd` command with `--commit`, which approves too.

The question names what would be approved, from the same list:

```text
This approves your squadrn profile: acme runs "touch x" when an agent stops, outside the sandbox. Look at it with sqd sync --dry-run.
```

Yes runs the command; in a script, where nobody can answer, it is refused. Codex does not support "ask" in a hook and would run the
command, so there it is blocked, for the user to run ([Hooks](https://learn.chatgpt.com/docs/hooks.md)). `sqd sync --yes` with nothing to approve, as after an update
of squadrn, is not asked about. Commands you type yourself, after `!` or in your own terminal, are not either.

## Consequences

- You can still let Claude set squadrn up. You answer once for each change of the profile, with the change in front of you.
- In auto mode that is a question where there was none.
- This is a net, as the rest of `guard-bash`: a script that runs `sqd sync --yes` is not seen. At `full` the sandbox stands behind it.
- With a remote, `sqd sync --yes` approves nothing, so only `pull` is asked about.
- At `safety = "off"` the hook does not ask, as the workspace has only the rule for squadrn's secrets.
- A second machine set up by hand gets one question more.
- Scripts that read the warnings of `sync` or `pull` for `safety` see other words. `--json` gets a list `grants` with the workspace, the
  kind and the value.

## Rejected

- **Refusing to approve inside a session.** squadrn cannot tell Claude's commands from the user's own after `!`, and editors set the same
  variables in their terminals. Both would be refused.
- **A deny rule for `sqd sync --yes`.** Claude could then not finish a setup or an update it was asked for.
- **Asking for every `sqd sync --yes`.** Most approve nothing, and a question that is always there gets a yes without a look.
- **A list only, without a question, in `init`.** It is the one moment when the whole profile is new.

## Status

Accepted. Changes part of ADR 0030, ADR 0037, ADR 0080 and ADR 0087.
