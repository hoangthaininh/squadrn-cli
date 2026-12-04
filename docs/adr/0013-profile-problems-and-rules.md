# 0013. Profile problem messages and how the profile rules are read

## Context

M2 turns the spec's profile rules into checks. `profile.invalid` lists every problem under
`profile has {count} problems`, but the spec names no wording for a single problem, and
several rules leave room for reading: which tiers the Pro rule covers, what an "open" rule
is for MCP tools, whether a domain may start with `*.`, and how `AppendTable` recovers from
an invalid result.

## Decision

1. Each problem is a path in the profile (`workspace.acme.agent.allow[0]`) and one sentence
   from the catalog keys `profile.problem.*`, under the same style test as every other
   string. Problems are sorted by path, then message, and repeats are dropped.
2. A TOML syntax error keeps the parser's reason with its line and column; a wrong value
   type gets squadrn's own sentence, because the parser's names Go types. An unknown key is
   a problem, not a silent drop.
3. A secret that is not a reference is never echoed: it may be the secret itself.
4. No tier of the Pro plan, and no `agent.model` or `agent.advisor` of a workspace bound to a
   Pro account, may name Opus: `opus`, `opusplan`, `best` (the same model as opus) or a full
   name with an `opus` part (`claude-opus-5-5`, `claude-3-opus-20240229`). Opus is not
   available with Pro ([Errors](https://code.claude.com/docs/en/errors)), and every one of
   those settings reaches a model as easily as `deep`.
5. An allow rule is open when it is a bare tool name, or its specifier is empty of anything
   but wildcards and path roots (`Bash(*)`, `Read(:*)`, `Read(**)`, `Edit(//**)`,
   `Read(~/**)`), or `domain:*`. A blank specifier, `Bash( )`, is not a rule. A bare
   `mcp__server__tool` names one tool and is allowed; `mcp__server` and a name with an empty
   part are not ([Permissions](https://code.claude.com/docs/en/permissions)).
6. A domain is a host name of one or more labels (`localhost`, `example.xn--p1ai`),
   optionally starting with `*.` as in the sandbox's `allowedDomains` examples; no scheme,
   path or port.
7. Every `tier.claude.<plan>` table and `[tier.codex]` must hold `fast`, `balanced` and
   `deep`; `[tier.codex]` itself is optional until a Codex account needs it (M7).
8. `AppendTable` validates the new content before writing and writes atomically, so no
   backup and no rollback are needed: the file is either the old one or a valid new one. A
   profile that is a symlink (a dotfiles repository) is written through the link, and a file
   saved by someone else while the table was checked is `state.file_changed`, left as it is.
9. A workspace directory that cannot be resolved on this machine (a parent without
   permission, a file in the way) is compared as written instead of failing the profile,
   which may be shared between machines.
10. Without `[defaults]`, `secret_backend` is the platform's store: `keychain` on macOS,
    `pass` elsewhere, as the spec's platform table says.
11. A decoder error that is neither a TOML problem nor an unknown key is a bug in squadrn and
    is `internal.unexpected`.

## Consequences

- The spec's extra strings sentence names `profile.problem.*`; its Pro rule covers every
  tier; the sample profile gains `[tier.claude.api]` for `acme-claude-ci`.
- M9 prints `Problem.Path` through `msg.Escape`, since table names come from the user.
- Checking `agent.model` against `internal/compat/agents.toml` waits for M5; until then a
  model is any alias or full name, and the toolchain list is fixed in code.

## Status

Accepted, 2026-12-04, decided under the project owner's delegation.
