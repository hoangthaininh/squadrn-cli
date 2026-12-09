# 0001. Write squadrn in Go and release it with GoReleaser

## Context

squadrn runs on developer machines next to agent credentials, and its hooks run on every tool
call an agent makes. The spec sets five requirements for the language and the release:

- one static executable with no runtime to install;
- fast startup, because hooks run on the hot path;
- cross-compilation to four targets (macOS and Linux, amd64 and arm64) from one CI machine;
- few dependencies, because the tool sits next to credentials;
- one maintainer can keep it alive for years.

Three options were compared. Rust gives the smallest binary and memory safety, but
cross-compiling for macOS needs extra tools such as cargo-zigbuild, and most crates would be
third-party. TypeScript on Bun is the quickest to write, but a measured binary was about
96 MB (23 to 40 MB gzipped) and started in about 25 ms, tied to one runtime. Go builds small
static binaries that start in a few milliseconds, cross-compiles with `GOOS` and `GOARCH` and
CGO off, and its standard library covers child processes, hashing and `embed`. Comparable
tools (`gh`, `direnv`, `chezmoi`) are written in Go.

## Decision

squadrn is written in Go and released with GoReleaser:

- Four targets, `darwin` and `linux` on `amd64` and `arm64`, built with `CGO_ENABLED=0`,
  `-trimpath` and `mod_timestamp` from the commit, so two builds of a tag give the same
  checksum. The version, commit and build date go in through `ldflags`.
- Archives are `squadrn_<version>_<os>_<arch>.tar.gz`, a name `install.sh` depends on.
- `checksums.txt` is signed with cosign keyless signing in GitHub Actions, as a
  `.sigstore.json` bundle; there is no private key to keep. An SBOM is attached.
- Releases are built only in CI from a `vX.Y.Z` tag. The signing identity is the
  `release.yml` workflow at that tag, so the workflow's file name is part of the contract.
- Two install paths: `install.sh`, which checks the checksum and, when cosign is installed,
  the signature, then installs to `~/.local/bin` without `sudo`; and a Homebrew tap.
- Dependencies are kept to a short list, each with a reason: `go-toml/v2`, `cobra` and
  `pflag`, `mvdan.cc/sh/v3/syntax`, `golang.org/x/term`. Everything else is the standard
  library. Development tools run as pinned `go run <module>@<version>` and stay out of
  `go.mod`.

## Consequences

- There is no self-update command: checking a cosign signature inside Go would pull in the
  large sigstore library. Users update with `brew upgrade squadrn` or by running the
  installer again; `sqd version` prints the right command for how it was installed.
- Every new dependency needs a recorded reason, and CI runs `govulncheck` on every commit.
  ADR 0009 adds testscript as a test-only dependency.
- Renaming `release.yml` or the repository breaks signature checks in existing installers.
- ADR 0025 refines the release: a Homebrew cask instead of a formula (GoReleaser deprecated
  `brews` in v2.10), `install.sh` as the Linux path, unsigned snapshots, and a release
  workflow that verifies the signature before publishing.

## Status

Accepted, 2026-12-02, recorded from the design spec.
