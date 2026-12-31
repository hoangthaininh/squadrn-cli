# 0080. A workspace may lower its safety rules

## Context

Every Claude session squadrn starts has the same rules: the sandbox on, no reading of `.env*` and key files, no force
push, no bypass-permissions mode, and `guard-bash`. A profile can add permissions, but cannot take a rule away. ADR 0074
left that open for the sandbox. Who does not want them has only `SQUADRN_DISABLE=1`, which also gives up the right
account. And somebody who lets squadrn use their own Claude Code (ADR 0079) would find it changed all at once.

How Claude Code combines files decides how this can work (Settings, "Settings precedence" and "Lists merge instead
of overriding"). The file given with `--settings` wins for a single value, but lists such as `permissions.deny` are
added up: no layer can take away a rule of the account's `settings.json`. That file is shared by every workspace
that uses the account.

## Decision

A key for each workspace, in the profile:

```toml
[workspace.acme.agent]
safety = "basic"   # full | basic | off; full when not set
```

| | `full` | `basic` | `off` |
| --- | --- | --- | --- |
| The right account, `guard-workspace`, session tracking, approved profile only | yes | yes | yes |
| squadrn's own secrets: no `internal secret-resolve` in a session | yes | yes | yes |
| Denied reads of `.env*`, `*.pem`, `*.key`; no force push; `guard-bash` | yes | yes | no |
| Bypass-permissions mode off | yes | yes | no |
| `sandbox.enabled` set to `true` | yes | no | no |

- **"No" means squadrn says nothing,** not that it turns something off. A sandbox the user turned on stays on, and
  `domains` still reach it.
- **Without the key nothing changes,** in no file and for no session.
- **An account's file has the rules all its workspaces share.** While each of them is `full`, that is what it holds
  today. When one that has the account in its pool is lower, sync takes the rules that one does not want out of the
  account's file. The others lose nothing: the settings file of each workspace has always held a full copy.
- **Outside every workspace an account stays `full`.** `sqd run claude --account <name>` there gets a settings file of
  squadrn's with these rules, once the account's own file no longer has them all.
- **`guard-bash` takes the level from the approved profile,** never from a variable alone. The session's
  `SQUADRN_WORKSPACE` and its project folder must name the same workspace. A repository can set variables in its own
  `.claude/settings.json`, and must not lower the rules that way. For the same reason the profile is found through the
  account's folder and through no other variable. In any doubt, and when the profile cannot be read, the level is `full`.
- **What `guard-bash` cannot check stays blocked at every level** (too long, too deep, too slow): it could hide a
  `secret-resolve`.
- **Codex:** the level decides about `guard-bash` only. Its hook stays as it is in `hooks.json`, so there is nothing to
  review again, and `sandbox_mode` is not touched.
- **Lowering is said in words.** Where a profile change is approved (`sqd profile pull`, `sqd sync`), a line after
  the diff names it: `warning: acme goes from full to off safety`. The change needs the same approval as any other.
- **Where it shows:** `sqd workspace show` has a row, its `--json` has `agent.safety`, and `sqd doctor` has an info
  line for each workspace below `full`. It is a choice, not a problem, and does not change the exit status. doctor
  and `init` ask for the sandbox's packages only when some workspace is `full`.
- **Adopting one's own Claude Code** (ADR 0079): when `sqd init` does so, the workspace it writes has `safety = "basic"`,
  visible in the profile. An existing workspace keeps its level.

## Consequences

- A machine whose sandbox cannot run has a way out that keeps the other rules.
- With `off` Claude can read a `.env` and push with `--force` when its permission mode lets it, and
  `--dangerously-skip-permissions` works.
- A real `claude` started with `CLAUDE_CONFIG_DIR` set, past the shim, has only the account's file, and so the
  rules of its lowest workspace.
- An older squadrn refuses a profile with this key. It matters only once somebody uses it.
- New code that adds a safety rule must place it in this table, and a test compares the files of a profile without
  the key with those of the version before.
- This rests on Claude Code 2.1.352, as tried on Linux (`docs/verification.md`, "Safety levels"): a rule in the
  account's file or in the `--settings` file is enough on its own, neither can take back what the other says, and
  `allowedDomains` alone does not turn the sandbox on. A repository's `env` can give a hook `SQUADRN_WORKSPACE`,
  `SQUADRN_HOME`, `SQUADRN_PROFILE_DIR` and `CODEX_HOME`, and cannot replace `CLAUDE_PROJECT_DIR`, `CLAUDE_CONFIG_DIR`
  or `HOME`.
- An account that uses the user's own `~/.claude` (ADR 0079) has no `CLAUDE_CONFIG_DIR`. Its `guard-bash` stays at
  `full` until that work gives the hook another way to the profile that a repository cannot set.

## Rejected

- **Moving every rule out of the account's file.** Simpler to explain, but it changes each machine, and takes the rules
  from sessions outside a workspace, for people who asked for nothing.
- **A level for the account.** An account may serve a client's workspace and one's own; the folder is what differs.
- **A key for each rule.** Ten switches that nobody can judge at a glance when approving a colleague's change.
  `allow` and `domains` stay the way to open one thing.
- **A key in `config.toml`, for one machine.** It would lower what a shared profile asks for with nobody seeing it.
  This can be added later for the sandbox alone, if machines that cannot run it turn out to be common.
- **Lowering with a flag or a variable.** Claude, or a script in a repository, could set it.

## Status

Accepted. Adds to ADR 0029, ADR 0072, ADR 0074 and ADR 0079.
