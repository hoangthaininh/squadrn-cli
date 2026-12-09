# Handoff: release

## Goal
`sqd self uninstall`, `install.sh`, the full `.goreleaser.yaml` (archives, checksums, cosign
signing, SBOM, release, Homebrew cask) and `.github/workflows/release.yml`. Done when
`make check` is green; `uninstall_restores_home` passes; the installer refuses a wrong
checksum and a wrong signature against a fake release server; and the GoReleaser snapshot
release runs.

## Allowed files
`install.sh`, `.goreleaser.yaml`, `.github/workflows/{release,ci}.yml`, `Makefile`,
`README.md`, `internal/cli/{self_uninstall,root,version}.go` and tests,
`internal/state/unline.go` and test, `internal/msg/catalog.go`,
`cmd/squadrn/{main_test,install_test}.go`, `testdata/script/{uninstall_*,help_layout}.txtar`,
`docs/spec.md`, `docs/adr/0025-release.md`.

## Decisions and reasons
Approved by the owner on 2026-12-09 ("ok duyệt hết theo đề xuất, làm đi"); all in ADR 0025.
- Homebrew is a cask (`homebrew_casks`), not the deprecated `brews` formula. It targets
  macOS, links `sqd` too, and clears the quarantine flag after Homebrew checked the SHA-256.
  On Linux, users install with `install.sh`. `sqd version` reads `Caskroom/squadrn/` as
  homebrew.
- `sqd self uninstall [--purge] [--dry-run] [--yes]`, with new texts `uninstall.*` added to
  the spec table.
- The branch was cut from `main` after PR #25 merged.
- `syft` and `cosign` are installed on this Mac with Homebrew.

Decided and recorded (no observable change, or forced by the tools):
- The snapshot is `goreleaser release --snapshot --clean --skip=sign` (`make snapshot`).
  Open-source GoReleaser has no `signs.if` (it is a Pro feature), and `cmd` and `artifacts`
  take no templates. Keyless cosign outside the workflow would ask for a browser sign-in and
  write the signer to the public Rekor log.
- `release.yml`:
  - runs `ci.yml` through `workflow_call`, with a concurrency group per tag;
  - checks the tap token, that the tag is a version, and that it is on `main`;
  - releases as a draft, verifies with the identity install.sh uses, then publishes.
- `install.sh` refuses:
  - a version outside `[0-9A-Za-z.+-]` that does not start with `d.d.d`;
  - checksums.txt without exactly one line for the archive;
  - a SHA-256 that is not 64 hex digits;
  - a squadrn in the archive that is a link or not a file.
  It extracts only `squadrn`, uses `--proto '=https' --tlsv1.2`, and replaces the binary with
  a rename. Its texts live in the script: it runs before any binary exists.
- PATH lines are removed by `state.PlanLineRemoval`. It picks between the two ways
  `AppendLine` can have joined the text by the recorded `before` hash.
- A failed `claude daemon stop --any` is reported only when `claude daemon status` (exit 1
  when none runs, per the CLI reference) says a supervisor runs.
- A folder holding a file the user changed is not deleted whole. The backups of kept files
  stay in the state folder. Empty folders squadrn made stay. The config folder stays.
- Only a release binary in the install.sh folder is deleted; anything else is left with a
  hint. Editor and line edits are saved to the manifest one by one.
- `sqd hel`, `helo` and `HELP` still suggest `help`, not the new `self`.
- `testdata` checks: `snapshot` lists every file and link under HOME. The fake `claude`
  answers `daemon stop` and `daemon status`. Extra script: `uninstall_keeps_user_changes`.

## Done and not done
Done: everything in the goal; four uninstall testscripts; `cmd/squadrn/install_test.go`
(sh and dash, 16 refusals each, a real HTTPS server and the real curl); README install
section; spec and ADR 0025.
Not done: no tag, no real release, no push to a tap (outside this milestone by request).
GitHub artifact attestations (SLSA L2) and the reproducible-build job are 1.0 goals in the
spec, not this milestone.

## Verification
- `make check`: exit 0 (golangci-lint 0 issues, govulncheck none, `go test -race ./...`).
- `make cover`: all packages over their floor, total 90.4%.
- `make snapshot` (`goreleaser release --snapshot --clean --skip=sign`, GoReleaser 2.20.2,
  syft 1.57.2): exit 0. It made 4 archives, 4 SBOMs, `checksums.txt` and the cask, and did
  not call cosign. The darwin/amd64 binary prints its version.
- `goreleaser check`: valid, no deprecated keys. `actionlint`: clean. `shellcheck -s sh
  install.sh` and `dash -n`: clean.
- Mutation check: disabling install.sh's checksum comparison fails 5 installer tests, and
  disabling the cosign check fails 2.
- No real account or token was used; every agent and cosign in the tests is fake.
- `/code-review` (high): 9 findings, all fixed, with a test where one was possible:
  - (important) the cask had no `sqd`;
  - (important) uninstall deleted a release binary it had not installed, and failed late on
    a root-owned one;
  - (important) the manifest was not saved between edits outside Apply;
  - (nit) `hel`/`helo` suggested `self`;
  - (nit) the plan showed the state folder deleted when its backups stay;
  - (nit) the purge count included stray files;
  - (nit) the release was published before its signature was verified, and an empty tap
    token was not caught;
  - (nit) two tags on one commit shared a CI concurrency group;
  - (nit) a trailing slash in SQUADRN_INSTALL_DIR gave a needless PATH hint.

## To check on a real machine (release)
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

## Risks for review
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
