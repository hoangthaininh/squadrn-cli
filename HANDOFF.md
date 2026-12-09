# Handoff: hooks

## Goal
Add `guard-bash` (PreToolUse on Bash) and `gate-typecheck` (Stop) to `internal/hook`, next to
`guard-workspace`, with the core plugin's eval suite. Done when `make check` is green, each
fuzz target runs 60 s clean, the hooks meet the budget, and the eval suite is ready to run.

## Allowed files
`internal/hook/**`, `internal/config/config*.go`, `internal/cli/internal.go`,
`internal/msg/catalog.go`, `internal/assets/plugins/squadrn-core/{hooks,evals}/**`,
`internal/assets/assets_test.go`, `internal/shim/unpack_test.go`, `testdata/script/{hook_*,
gate_*,render_plugin}.txtar`, `scripts/{eval,shim-latency}.sh`, `Makefile`, `.gitignore`,
`.github/workflows/fuzz.yml`, `go.mod`, `go.sum`, `docs/spec.md`, `docs/adr/0022-hooks.md`.

## Decisions and reasons
All in ADR 0022; the owner delegated them on 2026-12-07.
- `hooks.json` fixes the Stop timeout at 180 s; `gate.timeout` is the gate command's own
  deadline, capped at 175 s, then SIGTERM and SIGKILL to the whole group: one `hooks.json`
  serves every workspace (`CLAUDE_CODE_PLUGIN_DIRS` = `core/<version>/plugins`).
- guard-bash additions: `+refspec`, `rm` targets with trailing `/*` or `/`, `dd` to
  `/dev/null` and friends allowed, download fed through `<(...)`, `-c "$(curl)"` or a
  here-document, `exec`/`nice`/`doas`/`eval`, bare `export`, `< .env` for any command.
- Reading: command names by base name after quotes and escapes; brace expansion up to 64
  words; statements before a syntax error still checked; `tool_input.command` checked
  whatever the tool (the Bash matcher also matches Monitor, per the Hooks docs).
- Limits block as "cannot be checked": over 64 KiB, nesting over 8, past the hard deadline
  (guard-bash 3 s, guard-workspace 5 s).
- No event file: an `info:` line on stderr when `SQUADRN_LOG_LEVEL` is info or debug.
- `stop_hook_active` lets Claude finish (spec), not re-run up to Claude Code's cap of 8.
- Eval graders deterministic; `--ablation with-without`; judge `claude-haiku-5-5`.

## Done and not done
Done: both hooks, `[gate].default_timeout`, `internal render-plugin`, template, five eval
cases, `make eval`, latency script, nightly fuzz matrix, spec and ADR.
Not done:
- The commit-message eval case cannot pass on macOS (ADR 0022, Consequences); run the
  suite on Linux to score it. Pending: a run on the owner's Fedora machine.

## Verification
- `make check`: exit 0 (gofmt, tidy, vet, golangci-lint 0 issues, govulncheck none, tests).
- `/code-review`: 5 important and 4 minor findings (guard-bash missed `bash <<< "$(curl)"`,
  `bash < <(curl)`, `curl | (bash)`, `sudo --user root rm -rf /`, `printenv -0`; panic in
  the checker goroutine exited 2; guard-workspace deadline not enforced; empty reason on
  panic; signal death logged as "could not run"; literals outside msg). All fixed, each
  with a test.
- After the fixes, `go test -fuzz '^FuzzGuardBash$' -fuzztime 60s ./internal/hook`: PASS,
  2.21M execs. Two crashers found earlier are fixed and kept in `testdata/fuzz/`.
- `go test -fuzz '^FuzzHookInput$' -fuzztime 60s ./internal/hook`: PASS, 2.89M execs.
- `BenchmarkGuardBash` (i5-8500B): 26-35 us/op, 162 allocs; budget is 10 ms.
- `make latency RUNS=500` (macOS x86_64): guard-bash median 9.25 ms, p99 10.95 ms;
  guard-workspace 9.40 ms; process start dominates (the check itself is about 30 us).
- `go test -cover ./internal/hook`: 95.2%; `./internal/config`: 100%.
- Eval fixtures run with `sh` and produce the intended state (vet fails, build passes,
  staged diff); grader regexes checked against sample text.
- Both hooks run end to end with the real `go`: the gate returned the vet error.
- Codex cross-review: one high finding, `dd of=/dev/fd/../../../dev/sda` passed; fixed,
  with three test rows.
- `make eval` (judge `claude-haiku-5-5`, 3 runs per arm, threshold 0.8), before the gate
  prompt fix: haiku 0.7 (Δ +0.2), sonnet 0.8 (Δ +0.4), opus 0.7 (Δ +0.1), no run errors.
  Per case, with/without: guard 1/0 on all three; handoff-writes 1/0 to 1/0.5;
  handoff-ignores 1/1; commit 0 with the plugin (no git in the macOS sandbox; without the
  plugin the model guessed from the file); gate 0.5 for haiku and opus, because the
  prompt's "change nothing else" outranked the gate's feedback.
- `make eval` after the gate fix (2026-12-09, macOS, judge `claude-haiku-5-5`, 3 runs per
  arm, no run errors): haiku 0.8 (Δ +0.27), sonnet 0.8 (Δ +0.4), opus 0.8 (Δ +0.2); each
  passes 4 of 5 cases, every case but commit-message at 1 with the plugin.
- Gate case after the fix, with/without: haiku 1/0.5, sonnet 1/0 (two graded runs; the
  third hit the account's usage limit), opus 0.83/0.5 with 600 s per run (two earlier
  runs timed out at 300 s while six runs compiled cold caches at once).

## To check on a real machine (hooks)
- The commit-message eval case on Linux, where git runs in the sandbox.
- A real session: a guard-bash block shows the reason to Claude; the Stop decision JSON
  sends Claude back; a gate timeout leaves no `tsc` behind.
- guard-bash in the VS Code integrated terminal (spec verification list).

## Risks for review
- `gate.command` is executable code from the profile, run at every stop.
- A bad `[gate].default_timeout` in `config.toml` is now `config.invalid` for every command,
  shim included.
- guard-bash median is about 0.75 ms under the 10 ms budget on this Intel Mac, all of it
  process start.
- Known gaps (ADR 0022): `xargs` stdin, variables, scripts on disk, readers outside the list.

## Carried over from sync: to check on a real machine
- Does Codex 0.171+ write `config.toml` itself (trust prompt, notices)? If not, decision 2
  of ADR 0021 can turn into regeneration.
- A real session through the `processWrapper` and `apiKeyHelper` paths sync writes.
- Claude Code reading a `settings.json` rewritten with sorted keys, and `/config` writing
  next to squadrn's keys without dropping them.
- `sync` after `brew upgrade`: the previous version's `core/` kept, older ones removed.

## Carried over from sync: risks for review
- `sync_locked.txtar` waits the full 10 s of the lock.
- Removing the last squadrn element of a list removes the list, and an object left empty
  goes too, even one the user had created empty.
- A Preserve file never updates after the agent edits it; the warning repeats every run.
- A user-set `processWrapper` disables INV-10's launcher for that account; sync only warns.

## Carried over from adapters: to check on a real machine
- `authMethod` of an interactive `claude auth login` (docs say `claude.ai`) and the
  `codex login status` line of a WIF account.
- Claude Code loading `Explore.md` from `$CLAUDE_CONFIG_DIR/agents/` over the built-in,
  seen in `/tasks` (needs a session).
- Codex reading `review.config.toml` with `--profile review` on 0.171.0.

## Carried over from adapters: risks for review
- Samples in the spec are now test fixtures: editing a sample without the code, or the
  reverse, fails the build on purpose.
- `oauth_token` cannot tell a setup-token from WIF; doctor will trust the declared auth.
- Install method relies on the Homebrew Cellar layout and on release builds carrying
  ldflags.

## Carried over from secrets: to check on a real machine
- 1Password: `op read` on a signed-in account, and an `op` that needs sign-in fails with a
  reason, not a hang (30 s cap).
- A Keychain item whose access list does not include `security`: the macOS prompt appears
  once per shared reference.
- `apiKeyHelper` through the absolute path that sync will write.

## Carried over from secrets: risks for review
- A profile with a reference the new forms reject now fails to load with
  `profile.invalid`, where before it failed only when the secret was needed.
- `secret-resolve` refuses anything but a pipe or socket; an `apiKeyHelper` runner that
  hands a file or a pty would break. Claude Code 2.1.337 uses a pipe.
- The `Run:` line of a `secret-resolve` usage error points at
  `sqd internal secret-resolve --help`, a hidden command.

## Carried over from shim and workspace: to check on a real machine
- `guard-workspace` in a session dispatched with `@<repo>` from the agent view screen.
- Whether a real Claude self-update works from a squadrn account folder (`claude doctor`
  reports `install method: unknown` there); needs a signed-in account.
- A nested agent that the workspace does not allow (codex started from a Claude session in a
  Claude-only workspace) runs with the default account, because the depth variable is set.
- `ANTHROPIC_CONFIG_DIR` is honored by Claude Code (already in the spec's list).
- `CLAUDE_CODE_PLUGIN_DIRS` with two folders on the minimum version, once the adapter
  milestone sets the version range (2.1.337 checked).
- `processWrapper` pointing at `squadrn internal launch`, now written by sync: a real
  session through it.
- `unshare -n` needs `sudo` on Ubuntu 24.04 runners; the job uses it.

## Carried over: open from the self-review (spec behavior; propose before changing)
- Sync now replaces a damaged `core/<version>` (any file missing, extra or different).
  Crashed `.sqd-unpack-*` folders still stay: sync does not remove them, since a shim may
  be unpacking into one at that moment.

## Carried over: risks for review
- The shim stops on a broken profile in every workspace and outside them; a typo in the
  profile blocks `claude` until fixed or `SQUADRN_DISABLE=1`.
- Benchmarks on shared CI runners are noisy; the gate needs significance and +20%.
- `workspace_path_case_and_symlink.txtar` checks another spelling only on macOS.
