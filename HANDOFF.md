# Handoff: doctor

## Goal
`sqd doctor [--workspace <name>] [--json]`: check the machine and each workspace with
token-free commands only, print the spec's sample layout, match the JSON contract, and
finish under 3 s with no network. Done when `make check` is green and every doctor
testscript passes.

## Allowed files
`internal/doctor/**`, `internal/cli/{doctor,root}.go`, `internal/agent/{agent,run}.go` and
`run_test.go`, `internal/agent/claude/{auth,plugins}.go` and their tests,
`internal/secret/present*.go`, `internal/state/recover.go`, `internal/state/apply_test.go`,
`internal/msg/{catalog.go,error_test.go}`, `internal/ui/printer.go`,
`cmd/squadrn/main_test.go`, `testdata/script/{doctor_*,help_layout}.txtar`,
`docs/spec.md`, `docs/adr/0023-doctor.md`.

## Decisions and reasons
Approved by the owner on 2026-12-09 ("duyệt hết, dùng mã riêng"); all in ADR 0023.
- 15 new codes at exit 3, one per problem, so each `Run:` line is exact.
- Levels ok, info, warn, fail. Any warn or fail exits 3, and `errors` holds every one, so
  `ok` is false exactly when the exit is 3.
- Secrets checked for presence only: pass file, Keychain item without `-w`, env non-empty;
  `op:` is an info line pointing at `sqd secret check`.
- `configDirectory` and `loginExpiresAt` from `claude auth status` (CLI reference).
- Managed settings detected through their effect: core plugin not listed as enabled.
- Linux sandbox glob warning is an info line; stale `.envrc` checks dropped (ADR 0003).

Decided and recorded (no observable change):
- Probes run in parallel, 2 s each, in their own process group; the run is cut at 2.7 s.
- `claude auth status` parsing moved to `parseStatus` so it can be fuzzed.
- The hooks check runs before the core folder check, so a wrong binary reports
  `hook.binary_invalid`, not `state.core_missing`.
- The plugin `ok` line prints the binary's full path, as in the spec sample.

## Done and not done
Done: `internal/doctor` (machine and workspace checks), `sqd doctor` with `--workspace`,
`--json`, `-q`; `Printer.Run`; `secret.Present`; `state.Pending`; claude `PluginLoaded`;
probe group kill; 5 testscripts; 2 fuzz targets; spec, ADR 0023.
Not done: `sqd doctor --fix` (after 1.0 in the spec).

## Verification
- `make check`: exit 0 (tidy, vet, golangci-lint 0 issues, govulncheck none, race tests).
- `go test ./internal/doctor`: 30 problem cases, healthy machine, info lines,
  `--workspace`, hung agents finish within the budget.
- `go test -fuzz FuzzParseStatus|FuzzListsPlugin -fuzztime 15s`: PASS each.
- Built binary on a throwaway HOME synced with the real claude 2.1.340 and codex 0.171.0,
  under `sandbox-exec` denying network: 0.37 s, 0.39 s, 0.39 s; exit 3 (accounts signed
  out). The real `claude plugin list --json` was read as core loaded.
- No session was opened and no token spent: only `--version`, `auth status`,
  `plugin list --json`, `login status`.
- `/code-review` (high): 6 important findings, all fixed with tests or a manual run:
  probes still queued when the budget ended read as zero values (now a timeout); Ctrl-C
  left probe groups running, sync's too (now `agent.RunGroup` kills them and re-raises:
  exit 130, 0 of 7 children left); a missing or invalid account `settings.json` passed;
  the plugin finder ignored `enabled: false` on a parent and error lists; no `WaitDelay`
  in doctor's own runs; `commandBinary` split a path holding "exec ".

## To check on a real machine (doctor)
- A signed-in account: method, email, `configDirectory`, `loginExpiresAt` on a live login.
- `claude plugin list --json` shape on the minimum tested version (2.1.293).
- Managed settings that disable plugin folders give `plugin.not_loaded`.
- Linux: `bwrap` and `socat` missing gives the two `dependency.missing` lines.
- `codex login status` of a WIF account (still undocumented).

## Risks for review
- Exit 3 on warnings: a CI step running `sqd doctor` fails on an untested agent version.
- `instructions.not_excluded` compares `claudeMdExcludes` entries as exact strings.
- The launcher trial runs `squadrn internal launch` with the shell's environment.
- `RunGroup` re-raises SIGINT after `signal.Reset`; started with SIGINT ignored (a
  background job of a script), squadrn keeps ignoring it, as before.
- The plugin finder guesses from field names (`enabled`, `status`, `errors`); the real
  shape on 2.1.340 is read as loaded, other shapes are untested.
- PR #23 edits this file too; whichever merges second needs a rebase.

## Carried over from hooks: eval scores
- `make eval` after the gate fix (2026-12-09, macOS, judge `claude-haiku-5-5`, 3 runs per
  arm, no run errors): haiku 0.8 (Δ +0.27), sonnet 0.8 (Δ +0.4), opus 0.8 (Δ +0.2); each
  passes 4 of 5 cases, every case but commit-message at 1 with the plugin.

## Carried over from hooks: to check on a real machine
- The commit-message eval case on Linux, where git runs in the sandbox (ADR 0022,
  Consequences). Pending: a run on the owner's Fedora machine.
- A real session: a guard-bash block shows the reason to Claude; the Stop decision JSON
  sends Claude back; a gate timeout leaves no `tsc` behind.
- guard-bash in the VS Code integrated terminal (spec verification list).

## Carried over from hooks: risks for review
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
