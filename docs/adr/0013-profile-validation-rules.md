# 0013. Profile validation rules and appending tables

## Context

The profile work implements `profile.Load`, every validation rule, `WorkspaceFor`, `Model` and
`AppendTable`. The spec's rule list left several observable points open or wrong: how each
problem is worded, whether unknown keys count, what "Opus" and "an open allow rule" mean,
what a domain is, how a Codex account uses Workload Identity Federation, and how
`AppendTable` protects the file. Each point below is visible to a user or a script.

## Decision

1. **Problem sentences.** Each problem of `profile.invalid` is a `Problem{Path, Message}`.
   `Message` comes from catalog keys `profile.problem.*`, written like an error's first line
   (lowercase, no trailing period) and checked by the style test. `Path` is the TOML key
   path with control characters escaped. Problems are sorted by path, then message.
2. **Unknown keys are problems**, with the line they are on (`unknown key on line 12`), so a
   typo such as `comand` is not silently ignored.
3. **No Opus rule for Pro.** The planned rule (no Opus in `[tier.claude.pro]` nor in a Pro
   workspace's `agent.model`/`agent.advisor`) is dropped. Model configuration ("`default`
   model setting") says "Pro, Max, Ultra, Team, Enterprise, and Anthropic API: defaults to
   Opus 5.5", with Pro on Sonnet 5 only before v2.1.280, while Error reference still lists
   "Claude Opus is not available with the Claude Pro plan" without a version. A hard rule
   on that conflict could refuse a valid profile; the spec's verification list keeps the
   question (log in to a Pro account, read /model) and the rule can return with the answer.
4. **Open allow rules are refused**: a bare tool name; a specifier made only of wildcards and
   path roots (`*`, `:*`, `**`, `//**`, `~/**`); `domain:*`; a bare MCP server
   (`mcp__server`) or an MCP name with an empty or wildcard-only part (`mcp__server__*`). A
   full `mcp__server__tool` may stand bare. A blank specifier such as `Bash( )` is an
   invalid rule, and so is an MCP rule with parentheses, which Claude Code skips
   (Permissions, "Permission rule syntax", "Match by input parameter" and "MCP").
5. **Domains** have one or more labels (localhost and punycode are fine) and an optional
   leading `*.`; no scheme, path or port.
6. **Tier tables** each need `fast`, `balanced` and `deep`; `[tier.codex]` is optional.
7. **AppendTable** validates the whole new content before one atomic write, with no backup
   and no restore: an invalid result leaves the file untouched. It writes through a symlink
   to its target, keeps the target's mode, and returns `state.file_changed` when the file
   was saved while the new content was being validated. It reads `HOME` to expand `~` for
   that validation and returns `state.no_home` when `HOME` is not absolute.
8. **Default secret backend.** Without `[defaults]`, `secret_backend` is `keychain` on macOS
   and `pass` elsewhere, as the portability table already says for `init --template`.
9. **Unresolvable directories.** A workspace directory this machine cannot resolve (a parent
   without permission, a file in the way) is compared as written, not reported.
10. **WIF for Codex.** `auth = "wif"` needs `plan = "api"` only on Claude accounts. A Codex
    account with `wif` is valid with any plan or none, because Codex WIF (beta) runs in a
    managed ChatGPT workspace (OpenAI, "Workload identity federation",
    https://developers.openai.com/api/docs/guides/workload-identity-federation). Neither
    agent takes a `secret` with `wif`. A Claude `wif` account with no plan gets only the
    "required" problem. The spec gains a "Codex, wif" row in the `sqd account login` table,
    the shim unsets `OPENAI_FEDERATION_RULE_ID` and `OPENAI_IDENTITY_TOKEN_FILE` for every
    Codex account except `wif`, and the output of `codex login status` under WIF joins the
    verification list.
11. **Syntax errors.** A TOML syntax error stops the decoder, so it is reported as the only
    problem, with line, column and reason. Every value problem is still reported together.
12. **JSON Schema.** Generating `schema/squadrn.schema.json` moves to the management-commands
    work in the implementation plan.
13. **Problem paths of list entries** carry the index, `agent.allow[2]`, so a repeated or
    long list points at the entry to fix.
14. **`dir` may not contain control characters**: no directory matches a NUL, and the value
    reaches the shim.
15. **A newer schema is the only problem.** The rest of the file is not checked against
    this binary's rules, which a newer schema may have changed.
16. **`agent.model` accepts `default`**, the account's default model (Model configuration,
    alias table); `agent.advisor` does not.


## Consequences

- The spec's rule list, code contract, `sqd account add` step 5, login table, shim env
  listing, verification list and milestone table are updated.
- Messages never contain a `secret` value (INV-6); type errors use squadrn's words, never
  go-toml's Go type names.
- `agent.domains` entries with a port are refused, although Claude Code's
  `sandbox.network.allowedDomains` accepts `host:port` (Sandboxing, "Network isolation");
  a later change can allow them.
- `agent.model` and `agent.advisor` are checked by shape until `internal/compat` (the adapters work)
  lists known models; toolchains are a fixed list until then.

## Status

Accepted, 2026-12-05, approved by the project owner: items 1 to 12 with the plan, item 3
(dropping the Pro rule) and items 13 to 16 after the review of this implementation. Unknown
keys with their line (item 2) and `AppendTable`'s `state.no_home` (item 7) were added while
implementing and are approved with that review.
