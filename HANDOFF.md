# Handoff: M0 repository skeleton

## Goal
Milestone M0 of docs/spec.md: go.mod, cmd/squadrn, cobra root, `sqd version`, Makefile,
.golangci.yml, ci.yml, testscript skeleton, LICENSE, README skeleton, verify script kept verbatim.
Acceptance: `make check` green on CI on four platforms; `sqd version` prints the ldflags version.

## Allowed files
CLAUDE.md, HANDOFF.md, go.mod, go.sum, Makefile, .golangci.yml, .goreleaser.yaml, .gitignore,
LICENSE, README.md, cmd/squadrn/*, internal/cli/{root,version}{,_test}.go, testdata/script/*,
.github/workflows/ci.yml, .github/dependabot.yml, .claude/settings.json,
docs/adr/0009-testscript-for-cli-tests.md.

## Decisions and reasons
- Module `github.com/hoangthaininh/squadrn-cli` (owner given by the project owner).
- `go 1.27.0` + `toolchain go1.27.4`: equal values make `go mod tidy` drop the toolchain line.
- go-internal (testscript) added as a test-only dependency: ADR 0009.
- Minimal .goreleaser.yaml (builds and ldflags only) now, because `make build` and the CI snapshot
  need it in M0; archives, signing, SBOM, release, tap stay in M10.
- `sqd version` prints only `version.line`; tested agent range, update command and `--json` need
  compat (no milestone owns it yet), install-method detection and ui.JSON (M1).
- `version.line` and `error:` output are constants in internal/cli until internal/msg exists (M1).
- Without ldflags, version falls back to Go build info (module version, vcs.revision, vcs.time).
- Root command has RunE plus an Args check because cobra tests Runnable() before ValidateArgs;
  usage errors exit 2 and suggest the nearest command. Cobra's default completion is disabled.
- Own `help` command: cobra's prints the root help and exits 0 for an unknown topic.
- govulncheck runs via `go run ...@v1.10.0`, keeping it out of go.mod.
- `make verify` uses bash, not sh: the script requires bash. Targets docs and eval wait for M12/M7.
- CI: actions pinned to full SHAs, Dependabot for gomod and actions, Fedora 44 in a container
  with gcc for -race, runners macos-15-intel, macos-15, ubuntu-24.04.
- gosec G204/G304 excluded only in _test.go (tests run built binaries and use t.TempDir()).
- Git conventions (branch and commit format, no milestone ids, no AI attribution) live in a
  `## Git` section of CLAUDE.md, as spec "CLAUDE.md và rules" asks; `.claude/settings.json` sets
  `attribution` to empty strings per code.claude.com settings-reference (works on older versions).

## Done and not done
Done: every M0 scope item; CLAUDE.md is the spec template plus the `## Git` section.
Not done: nothing in M0 scope.

## Verification
- CI (ci.yml): check passes on fedora, ubuntu, macos-amd64 and macos-arm64; the smoke step runs
  the GoReleaser binary and matches `squadrn <version> (<40-hex commit>, built <date>)`.
- `make check` (darwin/amd64): `0 issues.`, `No vulnerabilities found.`, both packages `ok`.
- Fedora 44 container, go1.27.4: gofmt-ok, vet-ok, `No vulnerabilities found.`, tests `ok`
  (golangci-lint not run there).
- `TestVersion_PrintsLdflagsValues` passes: builds with -X flags, expects
  `squadrn 1.2.3 (abc1234, built 2026-12-04T10:00:00Z)`.
- `make build`: four binaries (darwin and linux, amd64 and arm64); the native one prints
  `squadrn 0.0.0-SNAPSHOT-<short sha> (<sha>, built <commit date>)`.
- `goreleaser check`: valid; `actionlint`: 0 errors.
- `go version -m` on the release build lists only cobra and pflag.

## Risks for review
- Spec updates needed: test-only row for go-internal in "Phụ thuộc"; compat has no milestone;
  `make verify` command; .goreleaser.yaml split between M0 and M10; verify script comments are
  Vietnamese while docs are English-only; CLAUDE.md template needs the `## Git` section, and
  "Nhịp làm việc" must name branches like `feat/profile`, not `feat/m2-profile`.
- `go install` builds show a pseudo-version with `+dirty` and a `-dirty` commit when the tree
  is modified; intended, but visible.
