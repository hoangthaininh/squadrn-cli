# squadrn-cli

Go CLI that binds project directories to Claude Code and Codex accounts (short command: sqd).
The design spec is docs/spec.md, an index, and the files under docs/spec/. It is the default for
every decision, not a cage. Code and ADRs cite its sections by name: find the name in the index.

## Commands
- make check   # gofmt, vet, golangci-lint, govulncheck, tests; must pass before any task is done
  A test that fails only under heavy load (a timeout, `context deadline exceeded`) is rerun
  alone; if it passes alone, rerun `make check` before calling it a flake.
- make test    # go test -race -parallel 16 ./..., including testscript
- make build   # goreleaser snapshot for four targets

## Finding your way in the code
- `cmd/squadrn/main.go` picks the mode by argv[0]: `claude` and `codex` run `internal/shim`, any
  other name runs `internal/cli` (one file per command). The package map is "Cấu trúc mã" in docs/spec/code.md.
- For "how does X work", "who calls X" or "what breaks if X changes", use the codegraph index before
  grep: the MCP tool `codegraph_explore`, or in a shell `codegraph explore "<question or symbols>"`,
  `codegraph callers <symbol>`, `codegraph impact <symbol>`. Setup is in CONTRIBUTING.md, "Coding
  agents"; if it is not installed, use grep.
- The index holds Go and YAML only. Grep `testdata/script/*.txtar` (end-to-end scenarios),
  `docs/` and `scripts/` yourself.

## Rules
- Work one milestone at a time, in the order of the "Kế hoạch triển khai" section of docs/spec/plan.md.
- Read only the spec files the current milestone needs, never all of docs/spec/.
- A new or renamed spec section is listed in the index of docs/spec.md; a test checks it.
- Every user-visible string lives in internal/msg; every error has a code from the error catalog.
- Follow the naming table in "Quy ước đặt tên trong mã nguồn".
- When compacting, keep the list of modified files and the test commands.
- Check facts about Claude models, the Claude API and Claude Code against https://platform.claude.com/llms.txt
  and https://code.claude.com/docs/llms.txt (open each page's .md form), not against memory.

## Git
- Branch: `<type>/<topic>` with a Conventional Commits type, e.g. `feat/foundation`, `fix/shim-recursion`.
- Commit subject: `type(scope): summary`, imperative, at most 72 characters, no trailing period.
- No milestone ids (`m1`, `(M0)`) in branch names, commit messages or PR titles and bodies.
- No AI attribution: no `Co-Authored-By` trailer for an assistant, no "Generated with" line, and no
  mention of the coding assistant in commit messages or PR text about other changes.
  `.claude/settings.json` turns Claude Code's attribution off.
- The project's agent setup in `.claude/` (`settings.json`, the skills in `.claude/skills/`) is
  tracked like any tooling: a PR that changes it says so plainly, as `chore(agent): ...`.
  This file and `.claude/skills/` are the only sources; the files other agents read
  (`.agents/`, `.codex/`, `.gemini/`, `.cursor/`) only point to them, so never copy text there.
  Personal files (`settings.local.json`, worktrees) stay untracked.
- One branch and one PR per milestone; never push to main.
- A PR with a change users can see adds a line under `## [Unreleased]` in CHANGELOG.md.
- Release often: whenever `[Unreleased]` holds something users should have, as a patch for
  fixes or `### Compatibility` alone and a minor for anything new or changed. The tag never
  goes on a feature commit:
  1. `make release` on a clean, current main opens `chore/release-vX.Y.Z` with the PR
     `chore(release): vX.Y.Z`. It picks the version from `[Unreleased]` (`VERSION=` overrides,
     such as an rc), renames that section to `## [X.Y.Z] - <date>`, adds an empty
     `[Unreleased]`, updates the compare links and writes the version into `.github/release`,
     which starts `release-check.yml` (macOS, Fedora, builds) here and `release-tag.yml` after the merge.
  2. Merging the PR is the only manual step. `release-tag.yml` puts the annotated tag on the
     merge commit and runs `release.yml`, whose preflight refuses any other commit and any
     changelog without the section.

## When the spec is wrong, incomplete or outdated
Prefer the better solution, and classify every departure from the spec:
- Decide and record: internal details with no observable change (internal structure, algorithms,
  extra tests, performance, fixing a wrong example in the spec). Note each one in the PR description.
- Propose and wait: anything a user or a script can observe (commands, flags, output, JSON,
  error codes, file formats, profile rules), new dependencies, package boundaries, new features.
  Give the reason and the trade-off, then stop for approval. Record approved changes as an ADR in docs/adr/.
- Never, whatever the reason: read or copy agent credentials, intermediate sign-in, call model APIs
  with subscription tokens, print or log or store secret values, write files into user repositories,
  add telemetry, weaken checksum or signature checks, break an INV-n invariant.
  The one exception is ADR 0078: the token of an `oauth-token` account goes from its owner's secret
  store into the environment of the official `claude` as that starts, and nowhere else.
- Current official Claude Code and Codex docs outrank the spec on how those agents behave.
  Cite the page and section, follow the docs, and list the spec sections to update.
