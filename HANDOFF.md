# Handoff: release notes

## Goal
Release notes that list the tested agent versions, the tracked docs changes and the commits
grouped by type; CHANGELOG.md points to them. A tag such as v0.1.0-rc.1 is a pre-release for
testing and never reaches install.sh's default or the Homebrew tap.

## Allowed files
`.goreleaser.yaml`, `.github/workflows/release.yml`, `Makefile`, `CHANGELOG.md`,
`tools/releasenotes/**`, `docs/adr/0028-*`, `docs/spec.md` (CHANGELOG row, release process,
ADR table), `HANDOFF.md`.

## Decisions and reasons
- Notes only on the GitHub release (ADR-0028): a file written back at release needs a commit
  after the reviewed tag.
- The previous tag is picked by semver in tools/releasenotes, not by GoReleaser's git order,
  so the v0.1.0 notes start from the last release and cover every rc.
- `prerelease: auto` and `skip_upload: auto` (GoReleaser docs, customization/release and
  homebrew_casks); release.yml skips the tap token check for a tag with a `-`.
- Approved by the user: pre-release handling folded into this branch.

## Done and not done
Done: GoReleaser groups and filters, tools/releasenotes with tests, release.yml wiring,
`make release-notes`, CHANGELOG.md, ADR-0028, spec.
Not done: the eval Δ is added to the notes by hand. Prerelease marking and skip_upload are
only seen on a real tag; check them on v0.1.0-rc.1.

## Before tagging v0.1.0-rc.1
- Create hoangthaininh/homebrew-tap and the HOMEBREW_TAP_TOKEN secret (needed from v0.1.0;
  not for an rc).
- Protect main on GitHub: the old srn push guard is gone once it is uninstalled.

## Verification
- `make check`
- `go test ./tools/releasenotes`
- `make release-notes TAG=v0.1.0-rc.1`
- In a scratch clone with tags: `GITHUB_TOKEN=dummy goreleaser release --clean
  --skip=publish,sign,sbom,homebrew,archive,validate --release-header <file>`, then read
  dist/CHANGELOG.md.
