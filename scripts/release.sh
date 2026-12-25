#!/usr/bin/env bash
# Opens the pull request of the next release (AGENTS.md, Git): from a clean, current main,
# it turns [Unreleased] in CHANGELOG.md into the next version's section, writes the version into
# .github/release, which starts release-check.yml and release-tag.yml (ADR-0066), commits both on
# chore/release-vX.Y.Z and opens "chore(release): vX.Y.Z". Merging that pull request is the
# only step left: release-tag.yml then tags the merge commit and starts release.yml.
# VERSION=v0.3.0-rc.1 picks the version instead of computing it from the changelog.
set -euo pipefail

die() { echo "release: $*" >&2; exit 1; }

[ "$(git rev-parse --abbrev-ref HEAD)" = main ] || die "switch to main first"
[ -z "$(git status --porcelain)" ] || die "the working tree has changes; commit or stash them first"
git fetch --quiet --tags origin main
[ "$(git rev-parse HEAD)" = "$(git rev-parse FETCH_HEAD)" ] || die "main is not the same as origin/main; pull first"

args=(-cut -date "$(date -u +%Y-%m-%d)")
[ -n "${VERSION:-}" ] && args+=(-version "$VERSION")
tag=$(go run ./tools/releasenotes "${args[@]}")
branch="chore/release-$tag"

git switch --quiet --create "$branch"
echo "$tag" >.github/release
git add .github/release
git commit --quiet --all --message "chore(release): $tag"
git push --quiet --set-upstream origin "$branch"
gh pr create --base main --title "chore(release): $tag" --body "Turns \`[Unreleased]\` into \`## [${tag#v}]\` in CHANGELOG.md and moves the compare links.

Merging it tags the merge commit \`$tag\` and starts the release (release-tag.yml)."
git switch --quiet main
