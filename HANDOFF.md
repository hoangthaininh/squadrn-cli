# Handoff: profile (M2)

## Goal
`internal/profile`: load `squadrn.toml`, check every rule of "Hồ sơ: squadrn.toml" and report
all problems at once, pick the workspace of a directory (INV-2), map a tier to a model, and
append a table without touching the rest of the file. Next milestone: M3.

## Allowed files
internal/{profile,secret}/*, internal/msg/catalog.go, internal/xdg/xdg.go and its test,
.github/workflows/fuzz.yml, go.mod, go.sum, docs/spec.md, docs/adr/0013-*.md, HANDOFF.md.

## Decisions and reasons
Decided under the owner's delegation (ADR 0013, observable): problem sentences in
`profile.problem.*`; parser reason kept for syntax errors, own sentence for type errors;
unknown keys are problems; secret values never echoed; Pro may not name Opus in any tier
nor in `agent.model`/`advisor` of a workspace on a Pro account; open rules include
wildcard-and-root specifiers and `domain:*`; domains of one or more labels, optionally `*.`;
every tier table needs all three tiers; `AppendTable` validates before writing, writes
through a symlink and refuses a file saved meanwhile (`state.file_changed`); an
unresolvable directory is compared as written; `secret_backend` defaults per platform.

Decided and recorded (no observable change):
- New dependency `github.com/pelletier/go-toml/v2` (named by the spec), decoded with
  `DisallowUnknownFields`, so unknown keys come with their position and decoding goes on.
- `xdg` imports no internal package, as the spec's dependency rule says: `Home` returns the
  sentinel `xdg.ErrNoHome` and callers report `state.no_home`. Spec contract updated.
- `secret.Ref` and `Ref.Valid` only; resolving waits for M4.
- Canonical workspace directories are computed once in `Load` (unexported), so
  `WorkspaceFor` does no symlink resolution per workspace; ties on equal length (only possible
  for the same directory, which validation rejects) break by name.
- Problem paths are escaped where they are built (`validator.add`, unknown keys, type
  errors), so a printer cannot forget; the fuzz target asserts no control character.
- `AppendTable` reads content and mode from one open file and re-reads before the rename;
  a test-only hook (`afterValidate`) simulates the concurrent save. A save landing between
  the re-read and the rename is still lost: the window is microseconds, not the seconds
  validation takes.
- `WorkspaceFor` falls back to resolving `Workspace.Dir` for a Profile not built by `Load`.
- Defaults: a Codex account's `plan` and a workspace's
  `policy` and `client` are free text; a workspace with no agent keys is valid.
- The toolchain list is fixed in code and `agent.model` is checked by shape only, until
  `internal/compat` exists (M5).
- Spec fixed: the sample gains `[tier.claude.api]` (its `acme-claude-ci` account uses plan
  `api`); the fuzz corpus lives in each package's `testdata/fuzz/<Target>/`, where `go test`
  reads it; `AppendTable`'s contract comment says validate-before-write.
- `TestLoad_SpecSampleIsValid` parses the sample straight from docs/spec.md, so the two
  cannot drift.
- fuzz.yml: nightly and manual, one job per target, 60 s each, `-fuzzminimizetime 5s`
  (minimizing at the default 60 s per new input ate the whole budget locally), failing input
  uploaded as an artifact.

## Done and not done
Done: every M2 deliverable and acceptance item.
Not done (later): printing problems under `profile.invalid` (M9, with
`sqd profile check`); model names against `agents.toml` (M5); JSON Schema generation
(`schema/squadrn.schema.json`, its own milestone). Still open from foundation hardening:
Printer write errors and primitives (before M3), the `go test -cover ./cmd/...` flake.

## Verification
- `go test -cover ./internal/profile/`: 97.6% (needs 85%); secret 100%.
- Accept and reject tests for every rule: `TestValidate_Rules` (90 cases), plus
  `TestValidate_SecretValueIsNotEchoed`, `_RepeatedProblemsAreReportedOnce`, `_Dir`,
  `_SameDirFoldsCaseOnDarwin`, `_UnknownAgentIsReportedOnce`, `TestLoad_TypeErrors`,
  `TestLoad_EscapesProblemPaths`.
- Review: two independent reviewers, a spec trace and /code-review; every confirmed finding
  is fixed above or listed under risks.
- `WorkspaceFor`: nested longest prefix, `acme` vs `acme-old`, symlink, case on darwin,
  20 shuffled table orders (INV-2), outside every workspace.
- `AppendTable`: comments kept byte for byte, separator cases, invalid result leaves the file
  and directory untouched, mode kept, symlink kept, file saved meanwhile, missing file,
  unreadable file, relative HOME.
- `FuzzProfileLoad` ran 30 s, and 20 s without minimizing (1.17 M execs), with no failure.

## Risks for review
- A Codex account with `auth = "wif"` and `plan = "api"` is accepted: the spec's rule holds
  literally, but whether Codex has workload identity at all is unchecked (M7, with Codex docs).
- `AppendTable` keeps CRLF content as is but appends with LF; `AppendTable` takes HOME from
  the environment, as the spec signature `(path, table)` leaves no room for `home`.
- ADR 0013 holds observable rule choices made under the owner's delegation ("tự quyết");
  the owner should confirm them at PR review.
- The Pro rule rests on the docs' statement that Opus is not available with Pro; the spec's
  open question (log in to a Pro account, read /model) is still unanswered.
- Foundation risks from the previous handoff still stand: case folding on case-sensitive
  APFS, `open {install_url}` being macOS-only, Recover recording an unreadable step.
