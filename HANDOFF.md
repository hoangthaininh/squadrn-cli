# Handoff: foundation hardening (after M1)

## Goal
Fix what a review of M0 and M1 found before M2 starts: crash safety and durability in
`state`, unsafe or inconsistent output in `msg`/`ui`/`cli`, home and symlink edge cases in
`xdg`, and CI/lint hygiene. Next milestone: M2 (profile).

## Allowed files
internal/{state,xdg,msg,ui,cli}/*, testdata/script/*, Makefile, .github/workflows/ci.yml,
.golangci.yml, .gitignore, go.mod, docs/spec.md, docs/adr/0009-*.md, docs/adr/0011-*.md,
HANDOFF.md.

## Decisions and reasons
Approved (ADR 0011): escape control characters in every message value and in printed areas,
paths and JSON keys; usage errors from the catalog (`unknown flag`, `unexpected argument`,
...), with a reason fitting the error and no suggestion equal to the argument; `--quiet`
without `--yes` never asks; `confirmation needed but {reason}`; last of `--color`/`--no-color`
wins; `state.no_home`; `cancelled` only when nothing was written; Unicode normalization of
paths is a known limit.

Approved (ADR 0012, follow-up PR): file system failures are `state.io_failed` and a file saved
mid-Apply is `state.file_changed`, through `state.IOError`; both used to render as
`internal.unexpected`. The why line was made neutral ("recorded any changes it had already
made") after review, so it also fits reads and a closed stdout.

Decided and recorded (no observable change):
- Apply stops at an ordinary failure (or a file changed since the plan): what was written is
  recorded, the rest left undone, the journal removed. Recover finishes every step it can,
  returns the errors of the others and still removes the journal. A conflict on a step whose
  backup exists still records the entry, so uninstall can restore the original.
- Directories created by state are fsynced into their parents (`mkdirAll`); Lock chmods the
  state dir to 0700; `release` is idempotent (`sync.OnceFunc`).
- Temp files are `.sqd-tmp-*` (short; Recover removes leftovers next to journal paths).
- Recover validates like Apply: clean absolute paths, hash format, backups under
  `<state>/backups/`; links or directories at a step path are conflicts; a mode-only change
  is re-applied. Manifest and journal reject trailing data; manifest rejects bad hashes and
  duplicate entries; an empty manifest always saves `"entries": []`.
- `Canonical` resolves a relative dangling link from the link's real directory.
- One Printer per run, owned by `app`; the help function reports write errors.
- Catalog `run` holds only the command and `note` the prose after it (or the explanation);
  `msg.RunParts` exposes the split and only the command is colored.
- `state.Writes()` counts files replaced or removed, so `cli` knows whether anything changed.
- `a.command` comes from `ExecuteC`, so errors raised before run hooks name their command;
  `cobra.EnableTraverseRunHooks` keeps root's hook running under subcommand hooks. Flag
  errors of an unknown kind are still `usage.invalid` (`usage.flag_error`).
- Code review fixes: mode-only changes take their backup in Recover; a failed `unchanged`
  check never records the step; temp cleanup reads the directory instead of globbing it;
  multibyte shorthands are named correctly; CI groups pushes to main by commit.
- `go mod tidy -diff` in `make check`; pflag is a direct requirement. CI cancels superseded
  runs only for pull requests. gosec exclusions for `internal/state/` became line-level
  `//nolint:gosec` with reasons; G702 stays excluded in tests (lock_test re-execs the binary).
- Spec fixed: `sync` saves the manifest once (line in "Các lệnh còn lại").

## Done and not done
Done: every finding the review marked high or medium, plus the low ones listed above.
Not done (later): Printer writes still ignore errors (ADR 0012 item 4); Printer primitives for tables, `Next:` hints, warnings, verbose lines and
the progress line, with a write mutex (before M3); the full `--json` path (flag errors in the
envelope, one envelope per run) arrives with the `--json` flag; recording parent directories
Apply creates (INV-5, M6/M10); stronger lint sets and Dependabot grouping (optional).

## Verification
- `make check` (darwin/amd64): `0 issues.`, `No vulnerabilities found.`, all six packages `ok`.
- Coverage: xdg 94.9%, state 87.8% (both need 85%), msg 96.4%, ui 97.4%, cli 97.4%.
- New tests: `TestApply_WriteFailureRecordsProgressAndRemovesJournal`,
  `TestApply_StopsWhenAFileChangedSinceThePlan`, `TestRecover_StepErrorDoesNotBlockLaterRuns`,
  `TestRecover_ConflictAfterBackupKeepsTheBackup`, `TestRecover_AppliesModeOnlyChange`,
  `TestLock_ReleaseTwiceIsHarmless`, `TestCanonical_RelativeDanglingLinkStartsFromItsRealDirectory`,
  `TestRender_EscapesControlCharactersInValues`, `FuzzEscape`, `TestConfirm_RefusalNamesTheReason`,
  `TestExecute_LastColorFlagWins`, `TestExit_CancelledSaysNothingChangedOnlyWhenTrue`.
- `FuzzEscape` and `FuzzCanonicalPath` ran 15 s each locally with no failure.

## Risks for review
- `go test -cover ./cmd/...` flakes about one run in four (also on main): children of the
  testscript binary race writing coverage metadata. `make check` does not use `-cover`; fix
  before M3 adds coverage thresholds to CI.
- macOS comparison folds case with `strings.ToLower`, also on case-sensitive APFS, and does
  not normalize Unicode (ADR 0011).
- `dependency.missing` suggests `open {install_url}`, which is macOS-only.
- Recover records a step it cannot read (except a delete) and reports the error; if the write
  had not landed, the entry claims squadrn wrote it, and its differing hash later reads as a
  user edit.
