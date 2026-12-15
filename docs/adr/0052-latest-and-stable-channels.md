# 0052. Two release channels: latest and stable

## Context

squadrn now releases often (ADR 0051, `make release`). A user who installs it to bind their
accounts wants a release that has run for a while more than the newest one. Claude Code
offers two channels for the same reason: `latest`, which gets each release when it ships,
and `stable`, "a version that is typically about one week old, skipping releases with major
regressions". On Homebrew the `claude-code` cask tracks stable and `claude-code@latest`
tracks latest (Claude Code docs, Advanced setup, auto-updates and release channels). squadrn
had one channel: every stable release went to the cask `squadrn` and to `install.sh` at once.

## Decision

- **latest.** Every stable release, as soon as it is public:
  - `release.yml` writes the cask **`squadrn@latest`** (`Casks/squadrn@latest.rb` in
    `hoangthaininh/homebrew-tap`), with `conflicts_with cask: "squadrn"`;
  - `install.sh` takes the channel as its argument or `SQUADRN_CHANNEL`:
    `curl … | sh -s latest` installs the GitHub latest release, as before.
- **stable.** The release that the cask **`squadrn`** holds.
  - `channel-stable.yml` runs daily. It moves the cask to the newest release that:
    - was published at least seven days ago;
    - is newer than the current stable;
    - is named by no open issue labelled `regression`.
  - It writes that release's own cask, attached to the release as `homebrew-cask.rb` by
    `release.yml`, with `conflicts_with cask: "squadrn@latest"`.
  - `install.sh` with no argument installs stable, reading the version from that cask's
    `version` line.
- **Defaults.** `brew install hoangthaininh/tap/squadrn` and `curl … | sh` both give stable.
  `SQUADRN_VERSION` still pins one version, and pre-releases stay out of both channels.
- **Update hints.** `sqd version` prints `brew upgrade squadrn@latest` for a binary in
  `Caskroom/squadrn@latest/`, and `brew upgrade squadrn` otherwise; `sqd self uninstall`
  names the same cask. The install method in `--json` stays `homebrew`.
- **Holding a bad release back.** Open an issue labelled `regression` that names its tag,
  such as `v0.3.1`. Promotion skips it and takes the newest older release that qualifies,
  never one older than the current stable.

## Consequences

- New users get a release a week old. Those who want each release opt in with
  `squadrn@latest` or `sh -s latest`.
- A fix reaches the stable channel a week after its release. A security fix that cannot wait
  is moved by hand: run `channel-stable.yml` after the seven days, or replace the cask in the
  tap.
- Releases before 0.3.0 have no `homebrew-cask.rb`, so the stable cask stays at 0.2.0 until
  a newer release is a week old.
- A binary from `install.sh` does not know its channel, so `sqd version` shows the stable
  command. A user on latest re-runs the installer with `sh -s latest`.
- The two casks conflict, because both install `squadrn` and `sqd`. Moving between them is
  `brew uninstall` of one and `brew install` of the other.

## Rejected

- **A promotion pull request for every release.** The maintainer chose automatic promotion,
  with the `regression` label as the brake.
- **Self-update with channels.** squadrn keeps no self-update. Homebrew and `install.sh`
  check signatures, and a self-update in Go needs the large sigstore library.
- **Latest as the `install.sh` default, as Claude Code's native installer does.** squadrn
  touches agent sign-ins, so the default favours the settled release.

## Status

Accepted.
