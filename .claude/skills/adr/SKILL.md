---
name: adr
description: Write the next architecture decision record for squadrn and keep its three places in step (the ADR file, docs/adr/README.md, the ADR table in docs/spec/decisions.md). Use when a change users or scripts can observe has been approved, or the maintainer asks for an ADR.
argument-hint: "<short title of the decision>"
---

Decision: $ARGUMENTS

AGENTS.md: a change a user or a script can observe is proposed first, and then recorded as an
ADR once it is approved. That covers commands, flags, output, JSON, error codes, file formats,
profile rules, new dependencies and package boundaries. An internal detail needs no ADR; note
it in the PR description. If no approval appears in the conversation, stop and ask for it.

1. **Number.** Take the highest file in `docs/adr/` and add one. Use four digits:
   `docs/adr/NNNN-<kebab-title>.md`.
2. **File.** Copy the shape of the latest ADR, in English:
   - `# NNNN. <Title>`
   - `## Context`: what is wrong or missing, with citations (official docs page and
     section, spec section).
   - `## Decision`: what users and scripts will see (command, flag, exact message text,
     JSON fields, error codes, exit codes), then how it works where that matters.
   - `## Consequences`: what gets better, the limits, and what new code must keep doing.
   - `## Rejected`: each alternative and why.
   - `## Status`: `Accepted.`
3. **Index.** Add a row to the table in `docs/adr/README.md`:
   `| NNNN | [<Title>](NNNN-<kebab-title>.md) |`.
4. **Spec.** Add a row after the last one in the ADR table of `docs/spec/decisions.md` (the rows start
   `| NNNN | `). Write it in Vietnamese, as one dense sentence of the observable decision.
   Then update each spec section the decision changes: command rows, JSON rows, the message
   table (`| \`key\` | \`text\` | when |`), error codes. Cite `(ADR-NNNN)` in each.
5. **The rest.**
   - If users can see the change, add a line under `## [Unreleased]` in CHANGELOG.md.
   - Every new user-visible string goes in `internal/msg/catalog.go`.
   - For a new command or flag, run `make docs`; for a profile key, run `make schema`.
6. **Check.** `grep -n 'NNNN' docs/adr/README.md docs/spec/decisions.md` shows both rows. Then run
   `make check`.
