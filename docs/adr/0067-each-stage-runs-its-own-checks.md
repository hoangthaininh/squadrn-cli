# 0067. Each stage of CI runs only its own checks

## Context

A pull request and a push to `main` built the four release targets, ran the suite without a network and
measured latency. Those matter to a release: nothing on `main` reaches a user before a tag. The push to
`main` repeated what the pull request had just run; of 131 such runs one failed.

The maintainer's rule: development must not wait for work a release needs, and the full flow runs only for
a release.

## Decision

| Check | Pull request | `main` | Release |
| --- | --- | --- | --- |
| lint, `go vet` for macOS, test on Linux | yes | yes | yes |
| bench | when the change can reach it | no | no |
| four builds, no-network (INV-9), latency, macOS and Fedora | no | no | yes |
| sign, publish, Homebrew | no | no | yes |

1. **`platforms.yml` is now `release-check.yml`** and also has `build`, `no-network` and `latency`. It runs
   as ADR 0066 says: on the pull request of a release, on its tag, and by hand.
2. **`ci.yml` keeps `lint`, `test` and `bench`,** and the required check `ci`.
3. **`lint` also vets the code for macOS.** Without the builds, nothing on a pull request would compile
   the files only macOS has. It takes seconds with the cache and needs no macOS runner.
4. **`main` still runs lint and test.** Two pull requests can each pass and break together, since a branch need
   not be current to merge; and only `main` writes the caches pull requests read (ADR 0040).

## Consequences

- A pull request with code has five jobs instead of eight. It waits about as long as before: the jobs ran
  side by side, and `test` and `bench` are the longest.
- A broken release build, a connection opened by the shim, or a macOS failure shows on the release's pull
  request, not on the one that caused it; still before a tag exists. For such a change, run
  `gh workflow run release-check.yml --ref <branch>` first.
- `bench` is still listed as skipped on `main`: it compares a pull request with its base.

## Rejected

- **Nothing on `main`.** It would save no waiting, since nobody waits for it, and lose point 4.
- **`no-network` on every pull request, as a check of an invariant.** The tag cannot be published without
  it, which is what the invariant needs.

## Status

Accepted. Changes ADR 0034 and ADR 0040 (which jobs a pull request runs) and ADR 0066 (the name and content of
`platforms.yml`).
