# 0051. Raise the tested agent range daily with automated checks

## Context

`max_version` in `internal/compat/agents.toml` is the newest Claude Code or Codex release
squadrn was tested with. `sqd version`, `sqd doctor` and each release's notes show it. Until
now it moved only when someone checked a release on a real machine. Claude Code ships
several `2.1.x` releases a week (Claude Code docs, Changelog), and so does Codex. The range
was days behind most of the time, and a release of squadrn could not be cut just to say it
was tested with a newer agent. The maintainer asked to release the way Claude Code does,
often, and approved this as the second step of that plan.

## Decision

- **`scripts/compat-check.sh <squadrn>`** checks squadrn against the `claude` and `codex` on
  PATH, without signing in and without spending a token:
  - it runs `sqd sync --yes` on a throwaway home with a sample profile;
  - it runs `sqd doctor --json` there and fails on any check with an `agent.`, `plugin.` or
    `launch.` code;
  - it runs `claude plugin validate` on every rendered plugin.
- **`agent-compat.yml`** runs every day:
  - It installs the newest npm release of both agents and runs the script with them.
  - When a newer release passes, it opens or updates the pull request
    `chore(compat): test with Claude Code X and Codex Y` on the branch `chore/agent-compat`.
  - That pull request raises `max_version` with `tools/compatbump` and notes
    `- Tested with <agent> <version>.` under `### Compatibility` in `[Unreleased]`.
  - A maintainer merges it like any pull request.
- **`### Compatibility` is a changelog section.** `make release` counts it as a patch, so a
  release that only raises the tested range is `X.Y.(Z+1)`.
- **`tools/compatbump` refuses** a pre-release, and a release at the `ceiling` or past it.
  Raising the ceiling stays a person's decision (ADR 0032). The run then fails without a
  pull request.
- **"Tested" now means** that the release passed `compat-check.sh`, or was checked on a real
  machine. The comments in `agents.toml` say so. Behaviour that needs a live session (hooks
  firing in a session, `/context`) is still checked by hand, as `docs/verification.md` lists.
- **`COMPAT_PR_TOKEN`.** A fine-grained token with Contents and Pull requests write on the
  repository lets `ci.yml` run on the pull request, since GitHub starts no workflow for a
  pull request opened with `GITHUB_TOKEN`. Without it, the pull request is still opened, and
  closing and reopening it starts the checks.

## Consequences

- The tested range follows the agents within a day, and each patch release can carry it.
- A release can pass the script and still break something only a session shows. The live
  checks in `docs/verification.md` remain the guard for that. The pull request's text says
  which checks ran.
- The job that runs npm code holds no token that can write. Only the second job, which runs
  the repository's own code, can push the branch.

## Rejected

- **Raising `max_version` without a pull request.** Every change to main goes through review
  and `ci`.
- **Signing in to a test account in CI.** It would put an agent credential in the CI
  secrets, which AGENTS.md rules out.
- **Pinning the npm versions.** The point is the newest release, as in `docs-check.yml`.

## Status

Accepted.
