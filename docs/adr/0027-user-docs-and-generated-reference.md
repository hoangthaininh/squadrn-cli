# 0027. User docs: generated command reference, help links, tier tables on account add

## Context

The documentation milestone asks for a command reference generated from cobra, a
troubleshooting entry for every error code, English-only scripts, and docs a newcomer can
follow end to end. Writing them against the real build turned up four gaps:

- The spec says `make docs` generates `docs/reference/` "from cobra". `github.com/spf13/cobra/doc`
  is not a dependency, pulls in go-md2man, and renders cobra's default layout, not squadrn's
  own `--help` (description, Usage, Examples, Commands, Flags, Docs link).
- Every `--help` ended with a link to the repository root, waiting for per-command docs.
  A link to each command's own page is 82 to 103 columns, over the 80-column limit every help
  page keeps.
- On a new template profile, the command the template suggests,
  `sqd account add claude acme-claude --auth subscription --plan max`, failed with
  `profile.invalid`: every Claude plan in use needs a `[tier.claude.<plan>]` table (ADR 0013),
  and no command wrote one.
- `scripts/verify-assumptions.sh` printed its report in Vietnamese, against the English-only
  default.

## Decision

- **Reference.** A golden test in `internal/cli` walks the command tree from `newRootCmd`,
  leaves out hidden commands and `help`, runs each command's `--help` through the real help
  renderer, and writes `docs/reference/<command path joined by _>.md`: a title, the help text
  in a code block, links to subcommands and the parent. `make docs` runs it with `-update`;
  `make test` fails when a page is stale, missing or extra. No new dependency.
- **Help link.** `Docs:` in every `--help` points at the folder
  `https://github.com/hoangthaininh/squadrn-cli/tree/main/docs/reference` (75 columns), where
  each command has its page `sqd_<command>.md`.
- **Tier tables.** `sqd account add` for a Claude plan the profile has no tier table for
  appends `[tier.claude.<plan>]` in the same append, shown in the preview: `fast = "haiku"`,
  `balanced = "sonnet"`, `deep = "opus"`, or `deep = "sonnet"` on `pro`, the models of the
  spec's sample profile. A plan that has a table is left alone.
- **Troubleshooting.** `docs/troubleshooting.md` has one `` ### `code` `` heading per catalog
  code; a test in `internal/msg` fails on a missing or extra entry and on an exit code that
  differs from the catalog.
- **Script language.** `verify-assumptions.sh` comments and output are English. The report's
  section numbers and order stay, so references such as "verification section 7" still hold.
- **Grammar.** `doctor.shim.ok` agrees with the number of agents: "claude resolves to …",
  "claude and codex resolve to …".

## Consequences

- The reference cannot drift from the build, and the pages show exactly what users see.
  About a hundred lines of test code replace a dependency.
- The help link needs one more click than a per-command link would.
- A new profile works with the commands its template prints. Users still see and own the
  tier table; changing models stays a profile edit.
- `docs/verification.md` stays in Vietnamese until `make verify` runs again on the two real
  machines.
- Spec sections updated: "Trợ giúp" (help link and sample), the `make docs` row, the
  `sqd account add` steps, and the `doctor.shim.ok` row of the strings table.

## Status

Accepted, 2026-12-09, approved by the project owner during the documentation milestone.
