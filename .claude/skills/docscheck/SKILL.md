---
name: docscheck
description: Review drift in the official Claude Code, Claude API and Codex docs sections squadrn tracks (tools/docscheck), check squadrn against each change, record new hashes, and add a new tracked section. Use when docscheck reports a changed section, when docs-check.yml fails, or when code starts relying on a documented behavior.
argument-hint: "[dep id, or 'add <url> <section>']"
---

squadrn relies on documented agent behavior. `tools/docscheck/docs.toml` lists each section it
relies on (`[[dep]]`: id, behavior, url, section, verified, hash, used_by). AGENTS.md: current
official docs outrank the spec on how the agents behave.

Request: $ARGUMENTS

## Review drift

1. Run `go run ./tools/docscheck` outside the sandbox. Note each `changed`, `missing` and
   `error` line. `new page` and `gone page` lines are only index changes.
2. For each changed dep, read its diff, its `behavior` line, and the code in `used_by`. Find
   where the spec relies on it: `grep -n '<id>\|<page url>' docs/spec/*.md`. Decide which case
   applies:
   - **Wording only.** squadrn still matches. Record it.
   - **A new fact squadrn should state.** Update the spec paragraph or row that relies on it,
     citing the page and section.
   - **Behavior squadrn depends on has changed.** Stop and describe the break, the code it
     touches and the fix. A fix users can observe needs approval first (AGENTS.md, "When the
     spec is wrong").

   Read the linked page in its `.md` form when the diff alone does not settle it.
3. Record:
   1. `go run ./tools/docscheck -record` writes `sections/` and `index/`.
   2. Copy each changed dep's "hash now" into `docs.toml`, and set `verified` to today.
   3. Run `go run ./tools/docscheck` again. It must report 0 changed.

## Add a tracked section

1. Append a `[[dep]]` to `docs.toml`:
   - `id` follows the existing ones, such as `claude.hooks.<topic>` or `claude.settings.<key>`;
   - `section` is the heading text exactly;
   - `hash` is `"sha256:"` followed by 64 zeros;
   - `used_by` names the packages or hooks.
2. Run `go run ./tools/docscheck -record` and copy the new dep's "hash now" into `docs.toml`.
3. Keep only the new `sections/<id>.md`. Inside a feature branch, undo unrelated churn with
   `git checkout tools/docscheck/index tools/docscheck/sections/<other>.md`. Index drift
   belongs in a docscheck PR.
4. Add a row for the dep to the table of tracked docs in `docs/spec/agent-docs.md`. Copy the shape of the
   `claude.hooks.notification` row. The third column is the page's `# ` title, which
   `curl -s <url>.md | grep -m1 '^# '` prints.

## Finish

- Run `make check`.
- A drift-only PR is `docs(docscheck): record <what changed>`. Its body lists each dep, what
  changed upstream, and what squadrn did about it.
