# 0033. Installing while only pre-releases exist, a signed install.sh, the cask after publishing

## Context

`v0.1.0-rc.1` is the only release, a GitHub pre-release. With no release marked latest,
`releases/latest` redirects to the list of releases, and `install.sh` stopped with "could not
find the latest release", without saying how to install the pre-release. A mistyped
`SQUADRN_VERSION` ended in a bare download error.

Other rough edges found while testing the release candidate:

- Off `PATH`, the installer ended with `Next: sqd init`, a command the shell cannot find yet,
  while the docs start with `sqd init --template`.
- `checksums.txt` is signed, but `install.sh`, the file users pipe into `sh`, was not in it.
- GoReleaser pushed the cask to the tap while the release was still a draft (release.yml
  publishes it only after checking the signature), so the cask could point at archives nobody
  can download, and at a release that is never published if the check fails.
- The pre-release banner of the notes said the install script and Homebrew "keep installing
  the latest release", which is false while no release exists. The header ended with a blank
  line and GoReleaser adds one more, so the notes showed three blank lines before
  "## Changelog". Commits scoped `(ci)` or `(docscheck)`, which only maintainers care about,
  were listed when their type was `feat` or `fix`.
- `sqd version` on a pre-release installed by the script printed the latest-release command,
  which fails while no release exists, and later moves the user back to the last release.
- `make verify` passed `--out docs/verification.md`, overwriting the hand-kept file.

## Decision

- `install.sh`:
  - when `releases/latest` lands on the list of releases, it stops and says there is no stable
    release yet, then prints the releases page and the command
    `curl -fsSL …/releases/download/v<version>/install.sh | SQUADRN_VERSION=<version> sh`;
  - a failed download names the releases page too;
  - the last line is `Next: sqd init --template` (or `squadrn …` when another `sqd` exists);
    off `PATH`, it follows the `export PATH=…` line and uses the full path of the binary,
    which works before the shell is restarted.
- `checksum.extra_files` adds `install.sh` to `checksums.txt`, so the cosign signature covers
  it. The installer's lookup matches the archive name exactly, so the extra line never matches;
  a test keeps an `install.sh` line in the fake release's checksums.
- The cask has `skip_upload: true`: GoReleaser only writes `dist/homebrew/Casks/squadrn.rb`.
  release.yml pushes that file to `hoangthaininh/homebrew-tap` with `HOMEBREW_TAP_TOKEN` after
  the release is published, for tags without a pre-release part. The workflow step lands with
  the separate rework of `.github/`.
- The pre-release banner reads "The install script and Homebrew install only stable
  releases", true with or without a stable release. `tools/releasenotes` prints the header
  without a trailing newline, since GoReleaser joins header and changelog with a blank line.
- The changelog also leaves out commits scoped `(ci)` or `(docscheck)`, whatever their type.
  A test reads the patterns from `.goreleaser.yaml` and checks sample subjects.
- `sqd version`, for a build installed by the script whose version has a pre-release part,
  prints `version.update_prerelease` ("Update with: the install script with SQUADRN_VERSION
  set to a version listed at …/releases") instead of the latest-release command.
  `sqd version --json` is unchanged: it carries the install method, not the command.
- `make verify` writes the script's default `verification-<os>-<arch>-<date>.md`, which git
  ignores; results are copied into `docs/verification.md` by hand.

## Consequences

- `curl … | sh` without `SQUADRN_VERSION` keeps failing until the first stable release, but
  with a message that says what to run instead.
- Until the release.yml step lands, a stable release does not update the tap at all; the tap
  repository must exist, with at least one commit, before the first stable release.
- The cask reaches the tap only after the signature check passed and the release is public.
- A downgrade from a pre-release to the last release now needs an explicit
  `SQUADRN_VERSION`.

## Addendum: the latest URL before 0.1.0, install.sh output, first stable notes

- Correction. The `releases/latest/download/install.sh` URL in the docs does not reach the
  "no stable release yet" message while only pre-releases exist: GitHub answers 404, `curl -f`
  prints its error and passes `sh` an empty script, and `sh` exits 0 with nothing installed.
  The message shows only when an `install.sh` downloaded from a pre-release runs without
  `SQUADRN_VERSION`. The README and the getting-started guide now lead with the stable
  commands, say they work once 0.1.0 is out, and give the pre-release command as a pattern
  with `<version>`, pointing to the releases page whose notes carry the exact command.
- `install.sh` output:
  - the `export PATH=…` hint writes a folder under `$HOME` as `$HOME/…`, the form the docs
    show, so the line can be copied into a startup file as is;
  - on Darwin, an x86_64 shell with `sysctl.proc_translated` = 1 runs under Rosetta: the
    script says so and installs the arm64 build;
  - an existing `sqd` that is a link to a binary named `squadrn`, as Homebrew's cask and
    `make install-local` make, is reported as another squadrn install rather than "another
    program". The script still installs as `squadrn` only; it never runs a program it did not
    install to find out what it is.
- The first stable release has no previous release, since a release skips pre-releases.
  `tools/releasenotes -previous` then prints the repository's root commit, so GoReleaser's
  changelog lists every commit after the root commit (the spec's first commit) instead of
  starting at the last release candidate. The tracked-docs part of the header still says
  "This is the first release."
- The release replaces an existing draft and its files on a re-run, and the changelog also
  leaves out the `(scripts)` scope.
