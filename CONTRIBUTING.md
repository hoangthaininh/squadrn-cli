# Contributing

Thanks for helping. squadrn sits in front of every agent session and next to sign-ins, so
changes favor small, tested and boring over clever.

## Before you start

- Bugs: open an issue with the bug report form, including `sqd doctor --json`.
- Features and changes to anything a user or script can see (commands, flags, output, JSON,
  error codes, file formats, profile rules): open an issue with the feature form first. These
  need an agreed design and an ADR before code.
- Security problems: see [SECURITY.md](SECURITY.md), not the issue tracker.

## Set up

| Tool | Version | Used by |
| --- | --- | --- |
| Go | the `toolchain` line of `go.mod` (go1.27.5); `go` downloads it when needed | everything |
| `git`, `make` | any recent | everything |
| golangci-lint | v2.15.0 | `make lint` |
| GoReleaser | v2.20.2 | `make build`, `make snapshot` |
| shellcheck | any recent | `install.sh` and `scripts/`, as CI runs it |
| uv | any recent | `make lint-workflows`, which runs actionlint v1.7.12 and zizmor 1.33.1 at the versions the Makefile pins |

govulncheck runs through `go run` at the version the Makefile pins. On Linux, `bwrap` and
`socat` are needed only to try Claude Code's sandbox.

```sh
git clone https://github.com/hoangthaininh/squadrn-cli.git
cd squadrn-cli
make check
```

| Target | What it does |
| --- | --- |
| `make check` | `make lint`, then `make test`: the same steps as CI. Must pass before a PR. |
| `make lint` | gofmt, `go mod tidy -diff`, go vet, golangci-lint and govulncheck. |
| `make lint-workflows` | actionlint and zizmor on `.github/workflows`. Needs uv. |
| `make test` | `go test -race ./...`, including the testscript scenarios in `testdata/script/` and the docs checks. |
| `make docs` | Regenerates `docs/reference/` from the command tree. `make test` fails when it is stale. |
| `make schema` | Regenerates `schema/squadrn.schema.json` from the profile types. `make test` fails when it is stale. |
| `make cover` | Coverage of every package, with per-package thresholds. |
| `make bench` | Hot-path benchmarks against `origin/main` (`BASE=`); fails when one is 20% slower. |
| `make latency` | Whole-process latency of the shim and the hook (`RUNS=`, and `BUDGET=` in ms to fail over it). |
| `make build` | Snapshot builds for darwin and linux, amd64 and arm64. |
| `make snapshot` | The whole release into `dist/` (archives, checksums, SBOMs, the Homebrew cask), unsigned and published nowhere. |
| `make release-notes TAG=v0.1.0` | Prints the top of the release notes `release.yml` builds for the tag. |
| `make release` | Maintainers: opens the pull request of the next release from `[Unreleased]` (`VERSION=` picks one). Merging it tags the merge commit and starts the release. |
| `make docscheck` | Compares the Claude Code and Codex docs sections squadrn depends on with the live docs. Needs the network. |
| `make install-local` | Installs your build and an `sqd` link next to it. |
| `make eval` | The core plugin's eval suite. It runs real model sessions and is billed. |
| `python3 scripts/ways-of-working/run.py` | Compares one session with several agents on one task. It runs real model sessions; see its README. |
| `make verify` | Checks squadrn's assumptions about the installed agents on a real machine, into `verification-<os>-<arch>-<date>.md` (ignored by git); copy what changed into `docs/verification.md` by hand. |

Tests never touch your real home folder, accounts or the network: testscript scenarios run in
a temporary `HOME` with fake `claude`, `codex` and `git` programs.

## Coding agents

Any agent can work here. `AGENTS.md` holds the instructions and `.claude/skills/` the skills;
the other files only point to them:

| Agent | Instructions | Skills | codegraph MCP server |
| --- | --- | --- | --- |
| Claude Code | `CLAUDE.md`, which imports `AGENTS.md` | `.claude/skills/` | `.mcp.json` |
| Codex | `AGENTS.md` | `.agents/skills/` | `.codex/config.toml`, once you trust the project |
| Gemini CLI | `AGENTS.md`, named in `.gemini/settings.json` | `.agents/skills/` | `.gemini/settings.json`, once you trust the folder |
| Cursor | `AGENTS.md` | `.agents/skills/` | `.cursor/mcp.json` |
| GitHub Copilot | `AGENTS.md` | `.agents/skills/` | `.mcp.json` |

`.agents/skills/` holds links to `.claude/skills/`. A new skill needs a `name` equal to its
folder and a link: `ln -s ../../.claude/skills/<name> .agents/skills/<name>`. A skill only a
person may start sets `disable-model-invocation: true` for Claude Code and
`allow_implicit_invocation: false` in its `agents/openai.yaml` for Codex. Agents other than
Claude Code may leave `$ARGUMENTS` in a skill as it is; it stands for the text of the request.

[codegraph](https://github.com/colbymchenry/codegraph) is optional. It gives agents a local
index of the code: who calls what, and what a change affects.

```sh
npm install -g @colbymchenry/codegraph   # not the unrelated package named codegraph
codegraph telemetry off                  # optional; the shared configs already turn it off
codegraph init --local-only              # builds .codegraph/, which stays out of git
```

The MCP server keeps the index current while an agent runs; elsewhere, run `codegraph sync`.

## Rules for code

- **Messages.** Every string a user sees lives in `internal/msg`. Every error has a code in
  the catalog, an entry in [docs/troubleshooting.md](docs/troubleshooting.md) (a test checks),
  and a "what, why, run" shape. Messages are ASCII, at most 100 characters a line.
- **Help.** Every `--help` fits 80 columns and has two or three real examples. After changing
  a command or flag, run `make docs`.
- **Secrets.** Never log, print or write a secret value; only references are stored. Never
  read the agents' credential files.
- **Writes.** Commands that change files plan first, show the plan, ask, and record what they
  wrote so `sqd self uninstall` can undo it. Nothing is written into users' repositories.
- **Tests.** New behavior comes with tests; a user-visible flow gets a testscript scenario. A
  new parser gets a fuzz target.
- **Dependencies.** A new module needs an ADR.
- **Naming.** One concept, one word, across packages, commands, TOML keys, error codes and
  docs.
  - Packages: one lowercase singular word, never `utils`, `common` or `helpers`. Go files are
    snake_case; one file per command in `internal/cli`, named after its path
    (`account_login.go`).
  - Types are nouns that do not repeat the package (`agent.Adapter`, not
    `agent.AgentAdapter`); no redundant suffixes such as `Data`, `Info` or `Item`. Functions
    are verbs for actions and nouns for queries, without `Get`. Acronyms stay upper case
    (`URL`, `JSON`); constants are camelCase.
  - Error codes are `<area>.<reason>` (`profile.invalid`); TOML keys are snake_case with
    singular table names; environment variables start with `SQUADRN_`.
  - Tests are `TestX_Behavior` (`TestWorkspaceFor_NestedRejected`); scenarios are
    `<command>_<case>.txtar`.
  - Minimal comments that say why.
- **Agent behavior.** What Claude Code and Codex do comes from their official docs, cited by
  page and section. `tools/docscheck` tracks those sections.

## Decisions

Architecture decisions live in [docs/adr/](docs/adr/), one file each, with Context, Decision,
Consequences and Status. Changing a recorded decision takes a new ADR that supersedes it.

## Git and pull requests

- Branch from `main` as `<type>/<topic>`, with a Conventional Commits type: `feat/…`,
  `fix/…`, `docs/…`, `refactor/…`, `test/…`, `chore/…`.
- Commit subjects follow `type(scope): summary`: imperative, at most 72 characters, no trailing
  period. For example `fix(shim): skip version-manager shims when resolving claude`.
- One topic per pull request. The pull request template asks what changed, why, and how you
  checked it; paste the commands and their results, and put the decisions you made along the
  way in the description.
- `make check` must pass. On a pull request CI runs lint and the tests on Ubuntu; the single
  `ci` check gates the merge. macOS (Intel and Apple silicon), Fedora, the
  release builds and the no-network run wait for the pull request of a release and its tag,
  which must pass them before anything is published. Run them by hand (Actions → release-check
  → Run workflow) before merging a change to platform code, the build or the network.
- Pull requests are squash-merged. Never force-push `main`.

## License

By contributing you agree that your contribution is licensed under the
[Apache License 2.0](LICENSE).
