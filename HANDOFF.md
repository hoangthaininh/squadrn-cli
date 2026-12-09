# Handoff: docs check

## Goal
`tools/docscheck` and `.github/workflows/docs-check.yml`. Done when `make check` is green and,
against fake docs pages, the tool reports `same`, `changed` and `missing` correctly.

## Allowed files
`tools/docscheck/**` (code, tests, `docs.toml`, `sections/`, `index/`),
`.github/workflows/docs-check.yml`, `internal/agent/help.go` and test (moved from
`internal/cli/sync_plan.go` and `sync_test.go`), `Makefile`, `docs/spec.md`,
`docs/adr/0026-docscheck.md`, `HANDOFF.md`.

## Decisions and reasons
Approved by the owner on 2026-12-09: the diff comes from stored section text, new pages from
stored page lists, and `-commands` is part of this milestone. All in ADR 0026.
- `-record` writes `sections/<id>.md` and `index/<host>.txt`, never `docs.toml`.
- A section runs from an exact-text ATX heading to the next heading of the same or a higher
  level. Headings in fences and in block quotes do not count. A duplicate heading is `missing`.
- The spec's 25 ids stay; 30 more ids `<id>.<part>` track other sections of the same
  behavior, 12 of them one per settings key in `agents.toml` (all but `$schema`).
- Status `error`. The exit status is bits: 1 for any change (including new or removed index
  pages, and a dep page that left its index), 2 for what could not be checked, 3 for both.
- `-commands`: a new subcommand exits 1. A listed one missing from `--help` is only printed,
  since `claude daemon` is hidden from `claude --help` (2.1.340).
- docs-check.yml: weekly and by hand. The check job is read-only and installs the newest
  agents with npm without signing in. A separate job with `issues: write` opens the issue or
  comments on the open one.

Decided and recorded (no observable change):
- `parseCommands` became `agent.ParseCommands`, shared by sync and docscheck. A test checks
  that neither `cmd/squadrn` nor `internal/...` depends on `tools/docscheck`.
- Fetches: HTTPS only; the three index hosts only, redirects included; 30 s; 8 MiB; User-Agent
  `squadrn-docscheck`.
- Spec fixes: the Codex index URL (`https://learn.chatgpt.com/llms.txt`; the old
  `developers.openai.com/codex/llms.txt` answers 308 to `learn.chatgpt.com/docs/llms.txt`), and
  `code.claude.com/docs/llms.txt` in the features table. `code.claude.com/llms.txt` serves the
  same file.
- docscheck output is for the maintainer and is not in `internal/msg`.

## Done and not done
Done: the tool, 55 deps with real hashes from the live docs on 2026-12-09, recorded
sections and page lists, the workflow, `make docscheck`, the spec, ADR 0026.
Not done: the workflow has not run on GitHub (no push). The baseline hashes record the docs
as they are today. Every squadrn behavior was checked against these pages in earlier
milestones; this milestone did not check each one again.

## Verification
- `make check`: exit 0. `make cover`: total 90.5%.
- Live run (2026-12-09): `go run ./tools/docscheck` gives 55 same, 0 changed, 0 missing,
  exit 0. `-commands` with Claude Code 2.1.340 and codex-cli 0.171.0: 0 new; `claude daemon`
  is not in the help; exit 0.
- llms.txt: all three indexes answer 200 with `- [Title](https://….md)` entries (231, 1030
  and 216 distinct pages). All 25 pages answer 200 without a redirect, and every dep's page
  is in its index (a test checks this against the recorded lists).
- `actionlint` on docs-check.yml: clean.
- No real account or token was used; `--help` opens no session.
- `/code-review` (high): 10 findings. 9 fixed, with a test where one was possible; 1 already
  in the code before this milestone, left open (below):
  - (important) `go run` turns exit 2 into 1. The workflow now builds the tool once.
  - (important) the Report step was skipped when npm failed, so a change already found was
    lost. It now runs unless the run was cancelled, and a step that did not run counts as
    not checked.
  - (important) exit 2 outranked 1, so an error hid a change. The exit status is now bits.
  - (nit) an agent missing from `agents.toml` would make every subcommand look new;
  - (nit) the recorded page list was assumed sorted;
  - (nit) `-commands -record` silently recorded nothing; it is now refused;
  - (nit) the issue body was cut by bytes inside a code fence; each part is now cut by lines;
  - (nit) a code block indented 4 or more spaces was not seen as code;
  - (nit) a one-line helper in the wrong file.

## Open: propose before changing
- `agent.ParseCommands` reads only the first word of each Commands line. It misses clap's
  `[aliases: …]`, which `codex --help` prints, so `codex a` (an alias of `apply`) is treated
  as a prompt and gets the workspace arguments, and `-commands` cannot see a new alias. The
  behavior predates this milestone. Fixing it changes what the shim does, so it needs
  approval.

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
