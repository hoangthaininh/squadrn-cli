# 0028. Release notes from commits, CHANGELOG.md as a pointer, pre-releases for testing

## Context

The spec lists `CHANGELOG.md` as "generated from Conventional Commits at release", and asks
the release notes to list the tested agent versions and every change in
`tools/docscheck/docs.toml`. Before this, GoReleaser wrote its default notes: every commit,
ungrouped, without either of those two parts.

A file that a release writes back into the repository needs a commit after the tag, or a
commit before it that guesses the tag. The tag must point at a reviewed commit on main
(release.yml checks it), so neither fits.

The first tags will be release candidates, such as `v0.1.0-rc.1`, used to test signing,
the install script and the Homebrew tap on real machines. With the old config, a
pre-release would have been marked as the latest release: `install.sh` and `brew upgrade`
would have installed it for everyone.

## Decision

- The notes live on the GitHub release only. `CHANGELOG.md` points there and says what each
  release's notes contain.
- GoReleaser groups the commits since the previous tag: breaking changes (`type!:`),
  features, fixes, performance, documentation, then other changes. `chore`, `ci`, `test`,
  `build`, `style` and `refactor` are left out, because a user runs none of them.
- `go run ./tools/releasenotes -tag <tag>` writes the top of the notes, which release.yml
  passes with `--release-header`:
  - the tested agent ranges, from `internal/compat`;
  - the docs.toml entries added, changed or removed since the previous tag, read with
    `git show <tag>:tools/docscheck/docs.toml`;
  - for a pre-release, a warning and the command that installs that version.
  `make release-notes TAG=…` prints the same text.
- The previous tag is chosen by semver precedence (`-previous` prints it for
  `GORELEASER_PREVIOUS_TAG`). A release starts from the last release, so the `v0.1.0` notes
  cover every `rc` before it. A pre-release starts from the tag just before it.
- A tag with a pre-release part is a pre-release:
  - `release.prerelease: auto` keeps GitHub from marking it as the latest release, so
    `install.sh` and the README install the last release;
  - `skip_upload: auto` keeps the cask out of the tap;
  - release.yml does not ask for `HOMEBREW_TAP_TOKEN` for a pre-release.

## Consequences

- One source for the notes; nothing is committed at release time.
- The commit subjects are the changelog, so the Conventional Commits rule in CLAUDE.md and
  CONTRIBUTING.md matters for users. A squash merge keeps the PR title as the subject.
- The eval Δ (spec "Eval") is still added to the notes by hand.
- `tools/releasenotes` is not part of the binary; a test checks it, as one does for
  docscheck.
