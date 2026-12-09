# 0026. Docscheck: sections, recorded text and page lists, exit codes, subcommand drift

## Context

The spec gives `tools/docscheck` a `docs.toml` of dependencies with one section and one hash
each, and asks for `same`, `changed` with a diff, or `missing`, for new pages in the Claude Code
index, and for `-commands`, which compares the newest agents' `--help` with
`internal/compat/agents.toml`. Building it raised these questions:

- **Diff.** A hash cannot be diffed; docs.toml keeps no text.
- **New pages.** Reporting a new page needs the list of pages already seen.
- **One section per id.** Several behaviors in the spec's table span sections that no single
  heading holds: `claude.auth-precedence` (precedence and the setup-token limits), the subagent
  model and its `effort` field, and the settings keys squadrn writes, which the comment in
  `agents.toml` says docscheck follows.
- **Failures.** A network error is neither `changed` nor `missing`, and a weekly job should not
  file an issue for an outage.
- **Hidden commands.** `claude daemon` is a subcommand squadrn relies on (`self uninstall`), but
  `claude --help` (2.1.340) does not list it.
- **Indexes.** The Codex index is `https://learn.chatgpt.com/llms.txt`;
  `developers.openai.com/codex/llms.txt` answers 308 to `learn.chatgpt.com/docs/llms.txt`.
  `code.claude.com/llms.txt` and `code.claude.com/docs/llms.txt` serve the same file.

## Decision

Approved by the owner on 2026-12-09 (diff from stored text, stored page lists, `-commands` in
this milestone).

- **Recorded text.** `-record` writes each section's normalized text to
  `tools/docscheck/sections/<id>.md` and each index's sorted page URLs to
  `tools/docscheck/index/<host>.txt`. A changed section is diffed against its recorded text; a
  test checks that every recorded text hashes to its docs.toml hash. docs.toml is never
  written: the maintainer reads the diff, checks squadrn, and updates `hash` and `verified`.
- **Indexes in docs.toml.** An `[[index]]` table per index; every dep's page must be on the host
  of one. Fetches go over HTTPS to those hosts only, redirects included, 30 s and 8 MiB per
  page, with a generic User-Agent.
- **Sections.** An ATX heading whose text equals `section` exactly, up to the next heading of the
  same or a higher level. Headings in fenced code and in block quotes do not count. Two headings
  with the text make the dep `missing` (ambiguous), so a hash is never taken from the wrong one.
  Normalization trims each line, collapses runs of whitespace and drops blank lines.
- **More ids.** The spec's 25 ids stay; an id with a further part
  (`claude.auth-precedence.setup-token`, `claude.settings.processwrapper`) tracks another section
  of the same behavior: 55 deps in all, 12 of them one per settings key (all but `$schema`,
  which is not a setting).
- **Status `error`, and the exit status as bits.** 0: nothing changed. Bit 1: a dep changed or
  went missing, a page appeared in or left an index, or a dep's page is no longer in its
  index. Bit 2: something could not be checked. A run with both exits 3, so an outage on one
  page does not hide a change on another. The workflow builds the tool once (`go run` turns
  every exit status into 1), opens an issue when bit 1 is set, and fails the run when bit 2
  is.
- **Subcommands.** A subcommand in `--help` and not in `session` or `non_session` fails the
  check (bit 1). One only in the list is printed but passes: the help cannot tell hidden from removed.
- **Workflow.** Weekly and by hand. The check job has `contents: read` only and installs the
  newest agents with npm (both docs list it: Claude Code Setup, "Install with npm"; Codex CLI,
  "npm"), without signing in. A separate job with `issues: write` runs no repository or npm code
  and opens the issue, or comments on the open one with the same title.
- **Shared parser.** `parseCommands` moved from `internal/cli` to `agent.ParseCommands`, so sync
  and docscheck read `--help` the same way. Nothing under `internal/` imports `tools/docscheck`;
  a test checks the binary's dependencies.
- **Texts.** docscheck's output is for the maintainer and is not in `internal/msg`.

## Consequences

- The recorded files are about 0.37 MB (270 KB of sections, 105 KB of page lists); a page
  edit shows as a reviewable diff in the PR that updates a hash.
- A heading renamed without other change reads as `missing`; the maintainer updates `section`.
- A hidden subcommand that was removed is not caught by `-commands`; it shows as "not in help"
  every week until checked by hand.
- Spec sections updated: "Theo dõi docs chính thức" (format, statuses, exit codes, indexes,
  `-record`, `-commands`), and the index URL in the Claude Code features table.
