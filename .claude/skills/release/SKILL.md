---
name: release
description: Open the pull request of the next squadrn release with make release, after checking that main is ready to ship.
argument-hint: "[vX.Y.Z or vX.Y.Z-rc.N]"
disable-model-invocation: true
---

Open the pull request of the next release. Merging it, which is the maintainer's decision,
tags the merge commit and starts `release.yml` (`release-tag.yml`).

Version asked for, if any: $ARGUMENTS

## Before

1. Make sure you are on `main`, the working tree is clean, and `git pull` leaves it equal to
   `origin/main`. If anything is off, stop and say what.
2. Read `## [Unreleased]` in CHANGELOG.md. If it is empty, say there is nothing to release
   and stop.
3. Check that the last CI run on main passed: `gh run list --branch main --workflow ci.yml --limit 1`.
   If it failed, stop and show the failure.
4. Say which version `make release` will pick, and why:
   - a breaking change raises the minor before 1.0 and the major from 1.0;
   - Added, Changed, Deprecated or Removed raise the minor;
   - fixes alone raise the patch.

   Print a preview with `go run ./tools/releasenotes -cut -date $(date -u +%F)`, then put the
   file back with `git checkout CHANGELOG.md`.

## Release

5. Run `make release`. If a version was asked for above, run `make release VERSION=<it>`.
   Run Go and gh commands outside the sandbox.
6. Wait for the pull request's checks with `gh pr checks <n> --watch`, the ones of
   `release-check.yml` (macOS, Fedora, builds) included: they are not required, but a tag that fails them
   publishes nothing and cannot be moved. A macOS job cancelled because no runner took it may
   be rerun with `gh run rerun <id> --failed`.
7. Report the pull request and its checks. Ask the maintainer whether to merge it. Never
   merge without their yes.

## After the merge, only when the maintainer said yes

8. Merge with `gh pr merge <n> --squash --delete-branch`.
9. Watch `release-tag.yml`, then `release.yml`: `gh run list --workflow release.yml --limit 1`.
10. Check the GitHub release: stable or pre-release, and its assets. For a stable release,
    check the cask version in `hoangthaininh/homebrew-tap`.
11. If a job fails, read its log:
    - A test that fails only under load, such as a timeout on a slow runner, may be rerun
      with `gh run rerun <id> --failed` on the same tag.
    - Anything else: stop and report it.
    - Never move or delete a release tag.
