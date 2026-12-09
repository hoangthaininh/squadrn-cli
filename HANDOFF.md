# Handoff: user docs

## Goal
README, docs/getting-started.md, docs/profile.md, docs/troubleshooting.md, docs/reference/,
SECURITY.md, CONTRIBUTING.md, ADRs 0001 to 0008, English for scripts/verify-assumptions.sh.
Done when every error code has a troubleshooting entry and `make docs` makes no diff.

## Allowed files
`README.md`, `SECURITY.md`, `CONTRIBUTING.md`, `docs/**` (not `docs/verification.md`),
`.github/ISSUE_TEMPLATE/bug_report.md`, `scripts/verify-assumptions.sh`, `Makefile`,
`internal/cli/help.go`, `reference_test.go`, `docs_commands_test.go`, `root_test.go`,
`testdata/script/help_layout.txtar`, and the three approved fixes below.

## Decisions and reasons
Approved by the owner on 2026-12-09, all in ADR 0027:
- `docs/reference/` comes from a golden test that runs each command's real `--help`, not
  from `cobra/doc` (no new dependency; pages match the help byte for byte). `make docs` runs
  it with `-update`; `make test` fails on a stale, missing or extra page.
- `Docs:` in every help points at the `docs/reference` folder: a link to each command's page
  is 82 to 103 columns, over the 80-column rule.
- `verify-assumptions.sh` prints English too, not only its comments.
- `.github/ISSUE_TEMPLATE/bug_report.md` asks for `sqd doctor --json`.

Bugs found by running the quickstart, fixed with the owner's approval:
- `sqd account add claude <name> --plan max`, the command the template profile suggests,
  failed on a new profile: no `[tier.claude.max]` table. `account add` now appends the
  missing tier table in the same append (haiku, sonnet, opus; sonnet for deep on pro).
  Testscript `account_add_tier_table.txtar`.
- `doctor.shim.ok` read "claude resolve to" with one agent. Now singular or plural.
- `workspace add` looked for lockfiles only at the top of `--dir`; the spec says up to two
  levels below (a bug from the management-commands milestone). It now reads the folder and
  two levels of subfolders with `os.ReadDir`, skips hidden folders, `node_modules` and
  `vendor`, does not follow links to folders, and reads at most 4096 folders (`--dir` on a
  whole home directory took under 1 s here). The skip rules and the cap are now in the spec.
  Testscript `workspace_add_scans_two_levels.txtar`.

Not changed, on the owner's decision: Claude Code 2.1.340 (current) is above the tested
range 2.1.293 to 2.1.337, so `sqd sync` needs `--force`. The docs explain it; raising the
range waits for `make verify` on Fedora and the Mac mini.

Decided and recorded (no observable change):
- Tests: every catalog code has exactly one `### \`code\`` entry with the catalog's exit code
  (`internal/msg`); every `sqd` command in the hand-written docs' `sh` blocks and code spans
  names a real command with valid flags and argument count (`internal/cli`).
- The spec's ADR index gained the missing rows 0025 and 0026.
- `docs/spec.md` stays in Vietnamese: it is the design spec, not user docs. `CHANGELOG.md`
  is generated at release (spec), not written here.

## Done and not done
Done: everything in the goal, ADR 0027, the spec updates (help, `make docs`, `account add`,
`doctor.shim.ok`, ADR index).
Not done:
- `docs/verification.md` is still Vietnamese until `make verify` runs again on the two real
  machines.
- The README's known limits (editors, deep links) describe untested behavior as untested.
- SECURITY.md promises no response time (the spec says best effort); the owner may add one.

## Verification
- `make check`: exit 0 (after the review fixes).
- `make docs` twice: the second run changes nothing (`diff -r` empty); 33 pages.
- Troubleshooting: `TestTroubleshooting_OneEntryPerCode` (42 codes, 42 entries) and
  `TestTroubleshooting_ExitCodesMatch` pass.
- Docs commands: `TestDocs_CommandsExist` passes; with `sqd acount list` and
  `sqd sync --nope` added it fails on both, so it catches wrong names and flags.
- Quickstart run with a build of this branch in a scratch `HOME` (`env -i`, real
  `claude` 2.1.340 and `codex` 0.171.0, nothing signed in, no tokens): `init --template`,
  `account add` (failed before the tier-table fix), `workspace add`, `sync` (needs `--force`
  for 2.1.340), `which claude`, `env`, `doctor` (fails only on "not signed in"),
  `workspace list`, `account list`, `profile status`. `account login` was not run: it opens a
  real sign-in.
- The sample profile in docs/profile.md loads with the real binary (`sqd workspace list`).
- `verify-assumptions.sh`: `bash -n` clean, no non-ASCII bytes, shellcheck shows the same 10
  findings as before. The script itself was not run (it starts real agents).
- `/code-review` (high): 2 findings, both fixed:
  - (important) getting-started said `workspace add` scans two levels below; the code checked
    only the top of the folder. The code now does what the spec says (above).
  - (important) an invalid `--plan` went into a tier table header; the table is now appended
    only for a known plan. Case added to `account_add_tier_table.txtar`.

## Carried over from docs check
- The docs-check workflow has not run on GitHub yet: run `gh workflow run docs-check.yml`
  once after merge.
- Open, propose before changing: `agent.ParseCommands` reads only the first word of each Commands line. It misses clap's
  `[aliases: …]`, which `codex --help` prints, so `codex a` (an alias of `apply`) is treated
  as a prompt and gets the workspace arguments, and `-commands` cannot see a new alias. The
  behavior predates this milestone. Fixing it changes what the shim does, so it needs
  approval.

## Carried over: spec items the code does not do (found while writing ADRs 0002 and 0008)
- The spec's risk table has the shim fall back to `--plugin-dir` when
  `CLAUDE_CODE_PLUGIN_DIRS` is turned off; the shim does not. Only doctor's
  `plugin.not_loaded` covers it.
- Schema migration as its own command: none yet, since only schema 1 exists.

## Carried over from release: to check on a real machine
- The first tag: the keyless signature, `cosign verify-blob` with the release.yml identity,
  the draft publish step, and the cask push with `HOMEBREW_TAP_TOKEN`.
- `brew install hoangthaininh/tap/squadrn` on macOS. Whether the quarantine step runs, both
  links appear, and `brew uninstall` removes them. Whether Homebrew on Linux installs the
  cask, which GoReleaser generated with `on_linux` URLs.
- `install.sh` from a real release on macOS (shasum) and Linux (sha256sum, dash), with and
  without cosign 3.
- `claude daemon stop --any` with no supervisor running: its exit status (the docs give
  none).
- `sqd self uninstall` on this Mac: the existing `~/.local/bin/squadrn` is a link to
  `~/.local/share/squadrn/bin`, an older layout this code does not know. Not run here.

## Carried over from release: risks for review
- Without cosign, install.sh checks integrity only: `checksums.txt` comes from the same
  place as the archive. The warning says so.
- The cask's `xattr` step bypasses Gatekeeper for an unnotarized binary. Apple may disable
  this.
- After uninstall, an account's `settings.json` that squadrn created holds `{}`. Account
  folders are kept, so this is outside INV-5.
- `install.sh` warns about any other `sqd` on PATH, an older squadrn's link included.

## Carried over from management commands: to check on a real machine
- `claude auth login --console` and the `authMethod` `claude auth status` then reports.
- `codex logout` output, and its exit status when nothing is signed in.
- VS Code, Cursor and Windsurf: the folder the extension starts the wrapper in, and that
  it passes the bundled binary as the first argument.
- `init --profile` over SSH asks for the key passphrase on the terminal.

## Carried over from management commands: risks for review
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
