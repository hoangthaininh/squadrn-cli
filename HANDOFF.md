# Handoff: management commands

## Goal
`sqd init`, `account list/show/add/login/logout/purge`, `workspace add`,
`profile pull/status/path`, `ide vscode install/status/uninstall`, and
`schema/squadrn.schema.json` generated from the Go types and checked in CI. Done when
`make check` is green and every testscript of the groups init, account, workspace and
profile passes.

## Allowed files
`internal/cli/{account,account_login,workspace_add,init,profile,ide,jsonc,git}.go` and
tests, `internal/cli/{root,workspace}.go`, `internal/agent/{agent,signin}.go`,
`internal/agent/{claude,codex}/auth.go`, `internal/doctor/workspace.go` and its test,
`internal/profile/{append,validate,files,template}.go` and tests,
`internal/config/{config,set}.go` and tests, `internal/state/{manifest,line}.go` and
tests, `internal/shim/shim.go`, `internal/ui/{confirm,printer}.go`,
`internal/msg/{catalog.go,error_test.go}`, `cmd/squadrn/{main,main_test}.go`,
`testdata/script/{init,account,login,workspace_add,profile,ide,help_layout}_*.txtar`,
`schema/`, `Makefile`, `docs/spec.md`, `docs/adr/0024-management-commands.md`.

## Decisions and reasons
Approved by the owner on 2026-12-09 ("ok duyệt hết, làm đi"); all in ADR 0024.
- P1 `account list|show`, with JSON.
- P2 a Claude Console account (plan api, auth subscription) signs in with `--console`;
  `--email <identity>` when the account has one.
- P3 `workspace add --claude --codex`.
- P4 `ide vscode`: a `claude-ide` link in the shim folder; settings edited with a
  hand-written JSON-with-comments editor that keeps every other byte; manifest by key.
- P5 `profile status` and `profile path`, with JSON.
- P6 a `line` field in manifest entries for the PATH line `init` appends.
- P7 `init` asks for the profile's Git URL when it has a terminal.
- P8 error code `profile.unsigned` (exit 1).
- P9 new plain texts in the spec table.
- The problems of `profile.invalid` are printed above the error, as its reason line says
  ("Fix each problem listed above") and as spec "sqd init" step 4 asks; nothing printed
  them before.

Decided and recorded (no observable change):
- The schema generator is a test (`make schema`, reflection, no new dependency); a second
  test ties every schema key to one the decoder reads.
- `profile.Parse(data, home, files)` checks a commit in memory; `init --profile` applies
  the same data-only check to the cloned commit.
- Git runs with hooks, fsmonitor and `ext::` off, no submodules, `--no-ext-diff
  --no-textconv` on diffs, and `--` before a clone URL.
- `agent.SignInProblem` and `agent.MethodName` are shared by `account login` and doctor.
- `config.Set` edits top-level keys of `config.toml` line by line.
- `fresh` in the test harness links to fake programs written once per test run: macOS
  checks every new executable on first run, and with 21 more scripts the queue pushed
  doctor's stub git past its 2 s limit.
- The spec's `workspace_add_detects_toolchains.txtar` name is kept for the workspace add
  script.

## Done and not done
Done: every command above; `claude-ide` shim mode; `Printer.Ask`, `Printer.Problem`,
`Printer.Interactive`; `state.AppendLine` and manifest key records; `config.Set`,
`trusted_commit` and `require_signed`; `profile.CheckFiles`, `Parse`, `Template`;
`schema/squadrn.schema.json` and `make schema`; 26 new testscripts; JSONC fuzz target;
spec and ADR 0024.
Not done: `self uninstall` (a later milestone) must take out the PATH line by its `line`
text and the editor setting by its flat key.

## Verification
- `make check`: exit 0 (tidy, vet, golangci-lint 0 issues, govulncheck none, race tests);
  `go test -race -count=1 ./cmd/squadrn` passed three runs in a row.
- `go test -fuzz FuzzJSONC -fuzztime 45s`: about 2 million runs, PASS.
- No real account was used and no token spent: every agent in the scripts is a fake.
- `/code-review`: 7 important findings, all fixed with a test:
  - `claude-ide` failed without `claude` on PATH even with a bundled binary;
  - editor sessions got `--setting-sources user`, dropping project settings;
  - `ide vscode install` never repaired a stale `claude-ide` link, and sync ignored it;
  - uninstall forgot the record of an unreadable settings file and removed the link;
  - `GIT_CONFIG_NOSYSTEM` dropped the system credential helper (osxkeychain);
  - running `init` again trusted unreviewed commits;
  - a Codex api-key login with an unresolved secret said "could not run codex".

## To check on a real machine (management commands)
- `claude auth login --console` and the `authMethod` `claude auth status` then reports.
- `codex logout` output, and its exit status when nothing is signed in.
- VS Code, Cursor and Windsurf: the folder the extension starts the wrapper in, and that
  it passes the bundled binary as the first argument.
- `init --profile` over SSH asks for the key passphrase on the terminal.

## Risks for review
- A profile repository cannot hold `.gitignore` (data-only rule).
- `account purge` of an account with no folder prints a line and exits 0.
- `profile pull` uses the branch's upstream (`@{upstream}`); a profile cloned some other
  way without one fails at `git rev-parse`.
- The JSONC editor rejects documents it cannot read and leaves them as they are; it does
  not support single-quoted strings or unquoted keys (VS Code writes neither).

## Carried over from doctor: to check on a real machine
- A signed-in account: method, email, `configDirectory`, `loginExpiresAt` on a live login.
- `claude plugin list --json` shape on the minimum tested version (2.1.293).
- Managed settings that disable plugin folders give `plugin.not_loaded`.
- Linux: `bwrap` and `socat` missing gives the two `dependency.missing` lines.
- `codex login status` of a WIF account (still undocumented).

## Carried over from doctor: risks for review
- Exit 3 on warnings: a CI step running `sqd doctor` fails on an untested agent version.
- `instructions.not_excluded` compares `claudeMdExcludes` entries as exact strings.
- The launcher trial runs `squadrn internal launch` with the shell's environment.
- `RunGroup` re-raises SIGINT after `signal.Reset`; started with SIGINT ignored (a
  background job of a script), squadrn keeps ignoring it, as before.
- The plugin finder guesses from field names (`enabled`, `status`, `errors`); the real
  shape on 2.1.340 is read as loaded, other shapes are untested.
- On a Mac, the first doctor run after a reboot can warn that git gave no answer in 2 s: the
  /usr/bin/git xcrun stub is cold.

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
