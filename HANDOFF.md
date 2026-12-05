# Handoff: foundation and profile review

## Goal
Review what M0, M1 and M2 shipped against the spec and the current Claude Code and Codex
docs, and fix what the review found. No new milestone work. Next milestone: M3 (shim and
workspace).

## Allowed files
cmd/squadrn/main_test.go, internal/{cli,msg,ui,state,xdg,profile}/**, testdata/script/**,
.golangci.yml, docs/spec.md, docs/adr/0014-*.md, HANDOFF.md.

## Decisions and reasons
Approved (ADR 0014; the owner delegated the choices on 2026-12-05):
- Profile rules from the docs: `ultra` plan; effort without `max`; tier values without
  `best` or `[1m]`; `[1m]` only after `sonnet`, `opus`, `opusplan` or a full name;
  `agent.advisor` limited to `fable`, `opus`, `sonnet` or a full name; allow rules that name
  the main field or start with a single `/` on `Read`/`Edit`/`Cd` are refused.
- `state.symlink` instead of `internal.unexpected` when `Apply` meets a linked file.
- Stream failures are `state.io_failed`: stdin read while asking, stdout/stderr writes
  (JSON, `--help`, every Printer line); `Printer.Err` keeps the first and the command exits 1.
- JSON `hint` is the command only; the prose goes to `note`; an unknown code is
  `internal.unexpected`.
- Help: `help` can be suggested; the Docs line links the README root; the program name in the
  Usage line is cyan; cobra's hidden `__complete` is an unknown command until completion.
- Shim (spec only, M3): unset `CODEX_API_KEY` and `CODEX_ACCESS_TOKEN` for Codex accounts.
- Printer primitives `Warn`, `Next`, `Verbose`, `Table`, `Path`, `Progress`, `Help`,
  `Brand`, `Err`; `msg.Known`; `msg.IOError` moved from state so ui does not import state.

Decided and recorded (no observable change):
- Coverage flake in `cmd/squadrn` under `-cover`: Go's runtime names the meta-data temp file
  from the clock alone, and macOS's microsecond clock lets two testscript children collide.
  Each child now writes to `GOCOVERDIR/child-<pid>`; `TestScript` gathers the counters after
  the scripts and drops the child meta-data (the test binary writes the same file).
- state: the manifest and the journal are validated symmetrically (clean absolute paths,
  hashes, backups under `<state>/backups/`, created/modified/delete invariants, content
  matching its hash, permission bits only); `Recover` removes temp files first, also with
  no journal; a mode-only change counts as landed only at its target mode; `backup` reads
  content and mode from one open file and refuses a file changed since the plan.
- `xdg.Canonical` resolves name by name like the kernel, so `link/..` is the parent of the
  link's target, not of the link; the link count is capped (ELOOP).
- `msg.Escape` also escapes LRM, RLM, ALM and the line and paragraph separators.
- `TestCatalog_MatchesSpecTexts` reads the spec's text table and checks every string
  exactly (it replaced a list of keys); `TestHelp_FitsEightyColumns` walks the command tree.
- testscript `sqd_unknown_command.txtar` renamed `root_unknown_command.txtar`.
- `.golangci.yml`: gosec G703 (taint path) excluded in tests, like G304; two `nolint`
  directives it made redundant were removed.
- Spec text fixed: lists merge across settings files (Settings, "Lists merge instead of
  overriding"), so copying the safety keys is kept for a self-contained file, not for
  effect; the 180 s gate cap is squadrn's own `hooks.json` value; domains with a port are
  stricter than Claude Code; `claude auth status` fields are undocumented (verification
  list); ADR table gained rows 0013 and 0014.
- Writers that do not hold the state lock (the shim in M3) must use their own temp prefix,
  since `Recover` removes `tempPrefix` files in the state and backup folders.

## Done and not done
Done: every item above. Not done: SIGKILL-while-holding-the-lock test (optional); shim
behavior itself (M3); README sections per command and the Docs anchors (M12).

## Verification
- `make check` (darwin/amd64): `0 issues.`, `No vulnerabilities found.`, all eight packages `ok`.
- Coverage: cli 96.8%, msg 95.0%, ui 97.8%, state 89.0%, xdg 96.9%, profile 98.0%,
  secret 100.0%; `cmd/squadrn` under `-cover` passed three reruns in a row.
- Fuzz: `FuzzProfileLoad` 30 s, `FuzzCanonicalPath` 15 s, `FuzzEscape` 10 s, no failure.
- Mutation checks, each made a test fail: field rule, anchored rule, `help` prefix
  suggestion, `__complete` rejection, `Printer.Err` wiring in `Execute`, mode-only landed
  check, new escaped runes, unknown JSON code mapping, first-write-failure tracking.

## Risks for review
- Profiles that used `effort = "max"`, `best` in a tier, `haiku[1m]`, an advisor outside the
  list, a main-field rule or a `/path` rule now fail to load. None of these worked as
  written in Claude Code.
- A closed pipe on stdout or stderr still ends the process with SIGPIPE before `Err` sees
  it, as for other Unix tools; `Err` covers full disks and closed descriptors.
- `Progress` draws on stderr only when stderr is a terminal; nothing calls it yet.
- Pro and Opus: still no rule (ADR 0013 item 3).
