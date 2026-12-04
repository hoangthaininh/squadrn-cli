# Handoff: M1 foundation

## Goal
Milestone M1 of docs/spec.md: `xdg` with path canonicalization; `msg` with the full error
catalog and messages; `ui` with three output modes, color order, `Confirm`, `ConfirmTyped`,
`Plan`, `JSON`; `state` with `WriteAtomic`, `Manifest`, `Lock` and the intent journal (INV-7).
Acceptance: table test of `ColorEnabled` over five conditions; style test over every string;
two processes contending for the lock, one gets `state.locked`.

## Allowed files
internal/{xdg,msg,ui,state}/*, internal/cli/{root,help,version}{,_test}.go, cmd/squadrn/main.go,
testdata/script/*, go.mod, go.sum, .golangci.yml, docs/spec.md, docs/adr/0010-*.md, HANDOFF.md.

## Decisions and reasons
- ADR 0010 (approved): `state.invalid`, `plan.machine`, `apply.recovery_conflict`; prompts need
  stdin and stderr terminals; `SQUADRN_HOME` layout; only `--color`/`--no-color` now; help layout.
- Journal stores each change's new content: `Recover` has no plan, so hashes alone cannot finish.
- Manifest saved once per Apply, before the journal is removed; the journal rebuilds entries.
- Apply backs up only content squadrn did not write; rejects a path named twice and paths that
  are symlinks (hashes follow links, rename would replace them) until M6 decides.
- Go's `File.Sync` uses `F_FULLFSYNC` on darwin; directory sync ignores EINVAL/ENOTSUP.
- `usage.invalid` shows `Did you mean "{x}"?` as its reason when there is a suggestion, as the
  spec's help example does; empty `{command}` renders `sqd --help`.
- `ExitCode("secret.unresolved")` is 1; `secret check` returns 3 itself in M4.
- A Run: entry starting uppercase is an explanation, printed without `Run:`; why lines wrap at
  min(terminal, 100) columns, so the 100-column style rule exempts them.
- Extra catalog keys: help text, `error:` label, `[y/N]`/`[Y/n]`, `usage.*` details.
- `--color` is a pflag value type, so a bad value fails even with `--help`.
- `Canonical` follows dangling symlinks (unmounted volumes) with an ELOOP bound.
- `--yes` answers `ConfirmTyped` too, so the `Run: sqd {command} --yes` hint always works
  (pending owner confirmation; no command uses it before M9).
- gosec G304/G703 excluded for internal/state only; G702 for tests (they re-run the test binary).

## Done and not done
Done: every M1 scope item; review fixes for duplicate paths, symlink targets, dangling links,
`--help --color bogus`, the hard-coded usage line.
Not done (by scope): JSON key merge, symlink changes and Apply ordering (M6); recording parent
directories Apply creates (needed for INV-5, M6/M10); `--json`, `-q`, `-v`, `--yes`, `--dry-run`.

## Verification
- `make check` (darwin/amd64): `0 issues.`, `No vulnerabilities found.`, all six packages `ok`.
- Coverage: xdg 95.8%, state 87.7% (both need 85%), msg 94.8%, ui 97.3%, cli 93.1%.
- `TestColorEnabled_DecisionOrder` (13 rows), `TestCatalog_StyleRules`,
  `TestLock_SecondProcessGetsStateLocked` (re-execs the test binary as the holder).
- `TestApply_INV7_CrashAtEachStep` stops after each of 7 durable steps; every file is old or
  new, then `Recover` finishes; `TestRecover_INV7_KeepsUserEditAndReportsIt`.
- `TestCallSites_SupplyEveryPlaceholder` parses every msg.New/msg.Text call in the module.
- Fedora 44 container as root (go1.27.4): `go test -race -count=1 ./...` all six `ok`.
- `FuzzCanonicalPath` ran 15 s locally with no failure (fuzz.yml arrives in M2).

## Risks for review
- Non-msg errors (permission denied, disk full) render as `internal.unexpected`, which tells the
  user to file a bug; a catalog code for I/O failures would need an ADR.
- A user edit to a squadrn-created file that a later plan deletes is backed up on disk but not
  referenced in the manifest; M6's planner must not overwrite user edits.
- macOS comparison folds case even on case-sensitive APFS volumes (spec rule kept).
- `dependency.missing` suggests `open {install_url}`, which is macOS-only.
