# Handoff: shim and workspace

## Goal
Build the shim and workspace milestone of the spec: `workspace` builds the environment, the
shim runs its six steps with anti-recursion and unpacks the core plugin, the launcher behind
`processWrapper`, the `guard-workspace` hook that enforces INV-10 (ADR 0016, 0017), and the
commands `which`, `statusline`, `env`, `run`, `workspace list` and `workspace show`. Next
milestone: secrets.

## Allowed files
cmd/squadrn/**, internal/{agent,assets,cli,compat,config,hook,msg,shim,workspace}/**,
testdata/script/**, scripts/{check-coverage,bench-compare,shim-latency}.sh, Makefile,
.github/workflows/ci.yml, docs/spec.md, docs/verification.md, docs/adr/001[5-7]-*.md,
HANDOFF.md.

## Decisions and reasons
Approved (ADR 0015, owner on 2026-12-05):
- `CLAUDE_CODE_PLUGIN_DIRS`: squadrn's folder first, the user's entries kept after it.
- New codes `workspace.not_synced` and `config.invalid`; the shim fails closed on a missing
  or invalid profile or config.
- Package boundaries: shim also uses assets, compat, ui; `internal/assets` has only
  `plugin.json`; `agent/claude` and `agent/codex` have only the env and launch arguments;
  new package `internal/config` (only `profile_dir`).
- Unknown account or workspace names are `usage.invalid` with a suggestion;
  `run --account` works outside a workspace; formats of `which`, `workspace show`,
  `statusline` (`{workspace} ({account})`, ASCII instead of `·`); string `io.run`.

Item 10 of ADR 0015, confirmed on 2026-12-05 (ADR 0017): with `SQUADRN_DISABLE=1` and
outside every workspace the shim still removes its own folder from `PATH` and sets
`SQUADRN_SHIM_DEPTH=1`; account variables and arguments stay untouched.

Approved after the real-machine checks (ADR 0016, `docs/verification.md`): INV-10 moves to
the `guard-workspace` hook on `UserPromptSubmit`, the launcher stays as an early refusal;
`processWrapper` is a string; compat has a `session` list ahead of the help cache.

Approved (ADR 0017): `guard-workspace` ships in this milestone, before the hooks milestone;
the shim renders `hooks.json` when it unpacks `core/<version>`; the hook blocks on a missing
or broken profile and on an unknown hook name, and lets unreadable input through.

Small additions inside item 6, not listed in the approved proposals: the details
`missing agent name` and `missing workspace name` for a missing argument.

Decided and recorded (no observable change):
- The launcher's matching rule moved to `workspace.Machine.CheckSession`, shared by the
  launcher and the hook; `Load` moved from `shim` to `workspace` so the hook does not import
  the shim; `internal_launch.go` became `internal.go` and holds both internal commands.
- `hook.Main` reads stdin and writes stdout and stderr; `hook.Run` returns a `Result`. The
  context deadline arrives with `gate-typecheck`, the first hook that waits on anything.
- `make latency` (`scripts/shim-latency.sh`) measures the shim and the hook from spawn; the
  CI job `latency` runs it on macOS arm64 and Ubuntu and reports to the job summary without
  a budget, since shared runners are noisy.
- `shim.Main(name, version, args)`: the version names the core plugin folder; `cli.Version()`
  provides it, so the shim does not import `cli`.
- Step order in code: `RealBinary` runs first, so `sqd which` can report the binary in every
  branch; `CheckSynced` runs last, so `which` can show the plan before the error. The order
  seen from outside is the spec's.
- The help cache is `agent-commands.json` in the state folder, read only when the first word
  is not in compat, at most 1 MiB. The performance row "reads only two files" holds on the
  common path.
- `--json` is a local flag of `env`, `which`, `workspace list`, `workspace show`;
  `env --format json` turns it on. Global `--json` waits for the milestone that adds it.
- `cli` has an `exitCode` error for commands that already printed their failure (the
  launcher and `which --json`).
- `agent.All()` is not written yet: the adapters are not complete, and `agent` cannot import
  `agent/claude` without a cycle; it belongs with the adapter milestone.
- testscript copies the test binary under each command name, so a `machine` command in
  `cmd/squadrn/main_test.go` builds the machine of every shim script: temporary HOME,
  profile, account folders, settings files, shim links to the copied binaries, fake agents
  that print their arguments and environment.
- From the self-review: the shim unpacks the core plugin for every plan that sets
  `CLAUDE_CODE_PLUGIN_DIRS` (also `codex` in a workspace that allows claude and
  `run --account`), not only Claude in a named workspace; an external worktree counts only
  when its git directory sits in the repository's `worktrees` folder and names the worktree
  back, as git does, so a forged `.git` file cannot claim a workspace; core plugin folders of
  other squadrn versions are dropped from an inherited `CLAUDE_CODE_PLUGIN_DIRS`
  (`EnvVar.Stale`); the launcher's `~/.claude` moved to `field.default_config_dir`;
  `make bench` fails when benchmarks break or disappear; `make cover` shows failing tests.
- Spec fixes: effort values without `max` left from ADR 0014 (contract comment, sample,
  agent table).
- New CI jobs: `coverage` (`make cover`), `bench` on pull requests (`make bench`, benchstat
  pinned, skipped while main has no benchmark), `no-network` (test binaries built with the
  network, then run under `sudo unshare -n` as the runner user).

## Done and not done
Done: everything in the milestone row and the `guard-workspace` hook (ADR 0017); every
script of the groups shim, env, run, which and workspace, the launcher and hook scripts, and
`statusline_prints_workspace_and_account.txtar`; the shim and hook budget on every platform.
Not done: `login_detects_identity_mismatch.txtar`, which needs `account login`.

## Verification
- `make check` (darwin/amd64): `0 issues.`, `No vulnerabilities found.`, all 16 packages `ok`.
- `make cover`: xdg 96.9%, profile 98.0%, shim 92.7%, state 89.0%, secret 100.0%, total
  94.9%.
- `BenchmarkShimResolve`: about 255 µs/op, 45 KB, 406 allocs. `TestShim_LatencyBudget`:
  median 0.26 ms, p99 0.57 ms over 500 in-process runs.
- Whole process, measured from spawn with the built binary and `/usr/bin/true` as the real
  agent, 500 runs each: running true directly has a median of 6.97 ms; through the shim in a
  workspace, 14.40 ms (p99 21.18 ms). The shim adds 7.4 ms median before exec, of which a
  Go binary that only execs true already costs 3.2 ms. The first run after a build is slower
  (cold page cache: profile package init 5.9 ms, 0.25 ms warm).
- `make bench BASE=HEAD`: skips, main has no benchmark yet. The slowdown check was tested on
  a doctored result (fails at +99900%, passes on equal runs).
- `actionlint .github/workflows/ci.yml`: no findings.
- `make cover` with the hook: hook 100.0%, shim 92.8%, total 95.1%.
- `make latency`, 500 runs, median: darwin/amd64 shim adds 7.33 ms, hook 9.06 ms (p99
  21.1 ms); linux/amd64 in Docker shim adds 4.49 ms, hook 5.23 ms (p99 33.6 ms); darwin/arm64
  in the CI job `latency` shim adds 5.21 ms, hook 7.55 ms (p99 21.8 ms).
- `CLAUDE_CODE_PLUGIN_DIRS` with squadrn's folder and a user folder joined by `:` loads both
  plugins on Claude Code 2.1.337 (debug log `Loaded 2 directory-loaded plugins`).
- Hook on Claude Code 2.1.337, test account not signed in, API at a closed port: `claude -p`
  and a `claude --bg` session dispatched into another workspace's folder (claimed spare of a
  service started from the first workspace) are blocked with the `launch.wrong_workspace`
  reason; the session's own workspace passes and stops at "Not logged in". No token spent.
  With the binary moved away, `cmd || exit 2` let the prompt through (Claude Code treats the
  shell's "No such file" on exit 2 as a failed hook); the rendered command now checks the
  binary first and blocks with `hook.binary_missing`.
- Recursion with real agents in Docker (linux/amd64), squadrn shims before and after the
  version manager, and with `mise env` on PATH: codex-cli 0.174.0 through mise, volta and
  asdf shims runs once with the workspace account; native Claude Code 2.1.337 too. Claude
  Code installed as a mise npm package fails the same way without squadrn (its postinstall
  does not run under mise), so it says nothing about the shim.

## To check on a real machine
- `guard-workspace` in a session dispatched with `@<repo>` from the agent view screen.
- Whether a real Claude self-update works from a squadrn account folder (`claude doctor`
  reports `install method: unknown` there); needs a signed-in account.
- A nested agent that the workspace does not allow (codex started from a Claude session in a
  Claude-only workspace) runs with the default account, because the depth variable is set.
- `ANTHROPIC_CONFIG_DIR` is honored by Claude Code (already in the spec's list).
- `CLAUDE_CODE_PLUGIN_DIRS` with two folders on the minimum version, once the adapter
  milestone sets the version range (2.1.337 checked).
- `processWrapper` pointing at `squadrn internal launch` (written by sync, next milestone).
- `unshare -n` needs `sudo` on Ubuntu 24.04 runners; the job uses it.

## Open from the self-review (spec behavior; propose before changing)
- `SQUADRN_SHIM_DEPTH` stays in the agent's environment, as the spec asks ("child agent
  processes inherit the environment without resolving again"). A shell or IDE started from
  a session that puts the shim folder back on `PATH` then skips resolution: `cd` to another
  workspace and `claude` keeps the first account, and three such levels stop with
  `internal.unexpected`. A fix (reset the depth when the inherited `SQUADRN_WORKSPACE`
  differs from the directory's, or count only shim-to-shim hops) changes observable
  behavior.
- Unpack does not repair a damaged `core/<version>` (folder present without `plugins`, or
  `plugins` without `squadrn-core`), and crashed `.sqd-unpack-*` folders stay; sync can
  clean both.

## Risks for review
- The shim stops on a broken profile in every workspace and outside them; a typo in the
  profile blocks `claude` until fixed or `SQUADRN_DISABLE=1`.
- Benchmarks on shared CI runners are noisy; the gate needs significance and +20%.
- `workspace_path_case_and_symlink.txtar` checks another spelling only on macOS.
