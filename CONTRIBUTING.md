# Contributing

Thanks for helping. squadrn sits in front of every agent session and next to sign-ins, so
changes favor small, tested and boring over clever.

## Before you start

- Bugs: open an issue with the bug report template, including `sqd doctor --json`.
- Features and changes to anything a user or script can see (commands, flags, output, JSON,
  error codes, file formats, profile rules): open an issue or discussion first. These need an
  agreed design and an ADR before code.
- Security problems: see [SECURITY.md](SECURITY.md), not the issue tracker.

## Set up

You need the Go version in `go.mod` (its `toolchain` line; `go` downloads it when needed),
`git`, and `make`. On Linux, `bwrap` and `socat` are needed only to try Claude Code's sandbox.

```sh
git clone https://github.com/hoangthaininh/squadrn-cli.git
cd squadrn-cli
make check
```

| Target | What it does |
| --- | --- |
| `make check` | gofmt, go vet, golangci-lint, govulncheck and every test. Must pass before a PR. |
| `make test` | `go test -race ./...`, including the testscript scenarios in `testdata/script/`. |
| `make docs` | Regenerates `docs/reference/` from the command tree. `make test` fails when it is stale. |
| `make schema` | Regenerates `schema/squadrn.schema.json` from the profile types. |
| `make cover` | Coverage, with per-package thresholds. |
| `make bench` | Hot-path benchmarks against `origin/main`; fails when one is 20% slower. |
| `make build` | Snapshot builds for darwin and linux, amd64 and arm64. |
| `make install-local` | Installs your build and an `sqd` link next to it. |
| `make eval` | The core plugin's eval suite. It runs real model sessions and is billed. |
| `make verify` | Checks squadrn's assumptions about the installed agents on a real machine, into `verification-<os>-<arch>-<date>.md` (ignored by git); copy what changed into `docs/verification.md` by hand. |

Tests never touch your real home folder, accounts or the network: testscript scenarios run in
a temporary `HOME` with fake `claude`, `codex` and `git` programs.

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
- **Naming.** Follow the naming table in `docs/spec.md` ("Quy ước đặt tên trong mã nguồn"):
  plain names without redundant suffixes such as `Data`, `Info` or `Item`. Minimal comments
  that say why.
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
- One topic per pull request. Describe what changed, why, and how you checked it; paste the
  commands and their results.
- `make check` must pass, and CI runs it again on macOS and Linux.
- Pull requests are squash-merged. Never force-push `main`.

## License

By contributing you agree that your contribution is licensed under the
[Apache License 2.0](LICENSE).
