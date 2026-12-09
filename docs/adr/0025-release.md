# 0025. Release: Homebrew cask, unsigned snapshots, the uninstall command's flags and output

## Context

The spec describes the release chain (GoReleaser, cosign, `install.sh`, Homebrew, `release.yml`)
and the steps of `sqd self uninstall`. Building them raised these questions:

- **Homebrew.** The spec's tap is a formula that "also works on Linux". GoReleaser deprecated
  `brews` in v2.10 for `homebrew_casks` ("Homebrew Formulas (deprecated) … Homebrew Casks should
  be used instead", [deprecations](https://goreleaser.com/deprecations/)). Deprecated keys go
  in the next major version. The cask docs do not say whether a cask installs on Linux.
  A cask installs into `Caskroom/`, not `Cellar/`, which `sqd version` read as an
  installer build.
- **Snapshots and signing.** The acceptance test is `goreleaser release --snapshot --clean`.
  Snapshot mode still signs. Keyless cosign outside the release workflow either waits for a
  browser OIDC sign-in, or, once signed in, writes the signer's identity to the public Rekor
  log. The `if` key that could skip signing in a snapshot is GoReleaser Pro only; the open
  source v2.20 rejects it. `cmd` and `artifacts` take no templates.
- **The uninstall command.** The spec has `sqd self uninstall [--purge]` and six steps, with
  no flags for a dry run or for scripts, no output, and no rule for a folder that holds a file
  the user changed.
- **The cask's quarantine flag.** The binaries are not notarized, so Gatekeeper would refuse a
  binary a cask staged with the quarantine flag.

## Decision

- **Cask, not formula.** `.goreleaser.yaml` publishes a cask to `hoangthaininh/homebrew-tap`;
  `brew install hoangthaininh/tap/squadrn` is the macOS path, and `install.sh` the Linux one.
  The cask links `sqd` as well as `squadrn`, the name every hint uses; Homebrew refuses to
  overwrite another `sqd`. The cask's post-install step runs `xattr -dr com.apple.quarantine` on the staged binary,
  following the GoReleaser casks docs. Homebrew has already checked the archive's SHA-256 by
  then. `sqd version` reports `homebrew` for a binary in `Caskroom/squadrn/` as it does for
  `Cellar/squadrn/`.
- **Snapshots skip signing.** The `signs` entry is the spec's, unconditional. `make snapshot`
  runs `goreleaser release --snapshot --clean --skip=sign`, and that is the acceptance command.
  Only `release.yml` signs, so every signature carries the workflow identity `install.sh`
  checks.
- **`release.yml`** runs all of `ci.yml` through `workflow_call`, with a concurrency group per
  tag. It then checks that the Homebrew tap token is set and that the tag is a version on a
  commit of `main`. GoReleaser creates the release as a draft. The workflow runs
  `cosign verify-blob` with the same identity string as `install.sh`, and only then publishes
  the draft, so a renamed workflow or repository fails the run before any install sees the
  release. The tap's cask commit lands before that check; if the check fails, the cask names
  a draft's files, which Homebrew cannot download, so nothing is installed.
- **`sqd self uninstall [--purge] [--dry-run] [--yes]`.**
  - It prints one plan: files and keys restored or deleted, the shell startup file and editor
    settings modified, and squadrn's folders and the installed binary deleted. Then it asks
    once, default No.
  - Without a terminal it needs `--yes`, as every write command does. `--dry-run` prints the
    plan only. `--purge` asks a second question first, with the `account logout` hint.
  - Supervisors stop before anything is written. A failed `claude daemon stop --any` is
    reported only when `claude daemon status` says a supervisor still runs: the docs give its
    exit status as 1 when none runs, and say nothing about `stop`'s.
  - A folder that holds a kept file is not deleted whole. The backups of kept files stay in the
    state folder, and uninstall says where. Empty folders squadrn made stay, since they cannot
    be told from the user's. The config folder (profile, `config.toml`) stays, and the plan
    says so.
  - Only a release binary in the folder `install.sh` uses (`SQUADRN_INSTALL_DIR`, or
    `~/.local/bin`) is deleted, with the `sqd` link next to it that points at it. A binary
    built from source, or a release binary anywhere else (a package, a copy in
    `/usr/local/bin`), stays and its path is printed. A Homebrew binary gets the
    `brew uninstall squadrn` hint.
  - Every edit outside `Apply` (PATH lines, editor settings) is saved to the manifest as it
    is made, so a later failure leaves a manifest that matches the disk.
- **The PATH line** is removed by `state.PlanLineRemoval`. It finds the recorded text and
  takes out the blank line `AppendLine` put before it. When `AppendLine` also ended an
  unterminated last line, it takes that newline out too, choosing between the two by the
  recorded `before` hash. An untouched file comes back byte for byte.

## Consequences

- `brew install` on Linux is untested; the Linux instructions name `install.sh` only.
- A local snapshot has no `checksums.txt.sigstore.json`. Installer tests use a fake release
  and a fake cosign, so they do not depend on it.
- If Apple disables the `xattr` bypass, the cask needs notarized binaries. `install.sh` is not
  affected, because `curl` sets no quarantine flag.
- Tests:
  - `uninstall_restores_home.txtar` (INV-5): a snapshot of every file and link under `HOME`,
    taken before `init`, `sync` and `ide vscode install`, matches the one taken after
    `self uninstall`.
  - `uninstall_keeps_user_changes.txtar`, `uninstall_removes_wrapper_and_ide_link.txtar` and
    `uninstall_stops_account_daemons.txtar` cover the rest of the uninstall rules.
  - `cmd/squadrn/install_test.go` runs `install.sh` under sh and dash, against an HTTPS fake
    release server with the real curl.
