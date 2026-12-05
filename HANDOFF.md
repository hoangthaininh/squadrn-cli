# Handoff: profile (M2)

## Goal
Implement milestone M2 of docs/spec.md: `internal/profile` with `Load`, every validation rule,
`WorkspaceFor`, `Model` and `AppendTable`, plus what it needs (`secret.Ref`, go-toml, the
`profile.problem.*` strings, `fuzz.yml`). Next milestone: M3 (shim and workspace).

## Allowed files
internal/profile/**, internal/secret/ref*.go, internal/xdg/xdg.go and its test,
internal/msg/catalog.go, go.mod, go.sum, .github/workflows/fuzz.yml, docs/spec.md,
docs/adr/0013-*.md, HANDOFF.md.

## Decisions and reasons
Approved (ADR 0013): per-problem sentences `profile.problem.*`; unknown keys are problems
with their line; no Opus rule for Pro (dropped: the docs disagree, see ADR item 3); list
entries named by index (`agent.allow[2]`); `dir` without control characters; a newer schema
is the only problem; `agent.model` accepts `default`; open allow rules refused; domain shape (labels, optional `*.`, no
scheme/path/port); every tier table needs fast, balanced and deep; `AppendTable` validates
before one atomic write, writes through a symlink, keeps the mode, `state.file_changed` on a
concurrent save; OS default secret backend; unresolvable dirs compared as written; Codex
`wif` with any plan (Claude still needs `api`), with the spec's login row, shim unset list and
verification entry; a syntax error is the single problem; JSON Schema generation moved to M9.

Decided and recorded (no observable change):
- D1: `xdg.Home` returns the sentinel `xdg.ErrNoHome`; callers report `state.no_home`. xdg no
  longer imports msg, as the dependency rule requires. Spec contract updated.
- D2: the spec sample's `acme-claude-ci` (plan `api`) had no `[tier.claude.api]`; added one.
  `TestLoad_SpecSampleParses` reads the TOML block from docs/spec.md and loads it.
- D3: fuzz corpus lives in each package's `testdata/fuzz/<Target>/` (where `go test` reads
  it); spec tree, fuzz paragraph and workflow table fixed. `fuzz.yml` uploads a failing input
  as an artifact instead of committing it.
- D4: canonical workspace dirs are computed once in `Load` (unexported field);
  `WorkspaceFor` resolves `Workspace.Dir` itself for a Profile not built by `Load`, and breaks
  equal-length ties by name so the answer never depends on map order.
- D5: `Problem.Path` is escaped with `msg.Escape` when built, since table names are user input.
- D6: `agent.model` / `agent.advisor` are checked by shape (aliases, `opusplan`, `claude-...`,
  optional `[1m]`, and `default` for `agent.model` only); tier values accept
  haiku/sonnet/opus/fable/best or a full name, without `[1m]`, as the spec lists. Toolchains
  are a fixed list until compat (M5). Codex plan is any string; Codex tier values are
  lowercase model tokens.
- D7: a decoder error that is not a TOML problem becomes `internal.unexpected`.
- Decoding: go-toml decodes into `map[string]any` (syntax and duplicate-key errors), then
  squadrn walks the tree itself, so type errors are its own sentences and every value
  problem is collected. Key lines come from go-toml's `unstable` parser, only when an unknown
  key is found (keeps `Load` fast for the shim).
- An account table with problems still counts as existing for workspace references, so a
  bad `agent` does not also produce "account does not exist".
- A duplicate directory is reported once, on the workspace whose name sorts later.
- `gate.timeout` must be a Go duration greater than 0 (an explicit `"0s"` is refused).
- `secret.Ref.Valid`: known prefix, non-empty rest, no spaces or control characters.
- `AppendTable` separates the new table with exactly one blank line and ends it with a newline.
- Test seam: `afterValidate` in append.go lets a test save the file mid-append.
- Review of this implementation, fixed:
  - A workspace with a bad `dir` stays in the profile, so the checks that span tables still
    see it and every problem is reported at once; the duplicate-directory check skips a
    missing or bad dir, so two bad dirs are not reported as the same directory.
  - The schema check is the pure `schemaProblem(n, oldest, newest)`, so the range sentence
    (`reads 1 to 2`), unreachable while `MaxSchema` is 1, is tested; with one readable
    schema the sentence names it (`reads schema 1`).
  - `TestLoad_EveryProblemKeyIsTested` fails when a `profile.problem.*` key appears in no
    test of the package; it found the untested range sentence. The syntax test now builds
    its pattern from the catalog sentence.
  - `TestWorkspaceFor_INV2Property` creates half the directories, so resolved and unresolved
    paths meet (macOS temp dirs sit behind the /var symlink).
  - `fuzz.yml` minimizes for 5 s, not 30 s, which would eat the 60 s budget.
  - Each new rule was mutation-checked: removing it fails `TestLoad_Rules`.
- Taken from the earlier implementation (merged in #8, replaced by this one): list indexes
  in problem paths, `default` for `agent.model`, the one-version schema sentence, and
  `AppendTable` reading content and mode from one open file (`readWithMode`).
- Spec fixed: `best` is "the same model as `opus`" (Model configuration alias table), not
  "Fable if the organization has access"; `agent.model` lists `default`.

## Done and not done
Done: everything in the M2 row. Not done (later milestones): resolving secrets (M4),
compat-backed model and toolchain lists (M5), callers of `Load`/`AppendTable` (M3, M9), JSON
Schema (M9).

## Verification
- `make check` (darwin/amd64): `0 issues.`, `No vulnerabilities found.`, all eight packages `ok`.
- Coverage: profile 97.9%, secret 100.0%, xdg 94.9%, state 88.3% (85% required); msg 96.4%,
  ui 97.4%, cli 96.8%.
- Acceptance: `TestLoad_Rules` (every rule has accept and reject cases, enforced inside the
  test); `TestAppendTable_KeepsEveryByteAndAddsTheTable`; `TestWorkspaceFor_IgnoresCaseOnMacOS`,
  `TestWorkspaceFor_ResolvesSymlinks`, `TestLoad_SameDirIgnoresCaseOnMacOS`,
  `TestLoad_SameDirThroughSymlink`; INV-2: `TestWorkspaceFor_INV2Property` (seed logged,
  `-inv2.seed=<n>` reproduces; a mutation that prefers the shorter prefix makes it fail);
  INV-6: `TestLoad_NeverEchoesSecretValue`.
- `FuzzProfileLoad`: 60 s locally, about 3.3 million execs, no failure.
- Throwaway benchmark (removed): `Load` of testdata/sample.toml plus one `WorkspaceFor`
  is about 0.36 ms/op on darwin/amd64, far inside the shim's 10 ms budget.

## Risks for review
- A syntax error's `Path` is usually empty (go-toml rarely knows the key); the message has
  line and column.
- `AppendTable` reads `HOME` itself (its signature has no home); a caller with a different
  home in mind would validate `~` dirs against `HOME`.
- The concurrent-save check compares bytes right before the rename; a save in the remaining
  microseconds is still lost (same window as `state.Apply`).
- Domains with a port are refused although Claude Code accepts `host:port`.
- Pro and Opus: Model configuration says Pro defaults to Opus 5.5, Error reference still has
  "Claude Opus is not available with the Claude Pro plan". No rule until a real Pro account
  is checked (spec verification list).
- Problem paths sort as text, so `allow[10]` comes before `allow[2]`.
