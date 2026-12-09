---
name: commit-message
description: Writes a commit message for the staged changes in the repository's own commit convention, or Conventional Commits when it has none, and commits after confirmation.
disable-model-invocation: true
---

1. Read only the staged changes with `git diff --staged`. Ignore unstaged and untracked
   files. If nothing is staged, say so and stop.
2. Find the repository's commit convention, in this order:
   - commit rules in `CLAUDE.md`, `AGENTS.md`, `CONTRIBUTING.md` (or `docs/CONTRIBUTING.md`,
     `.github/CONTRIBUTING.md`), a commitlint config or a `.gitmessage` template;
   - otherwise the pattern of the last 20 subjects in `git log --format=%s -n 20`, when most
     of them share one.
   Follow what you find: subject format, scopes, case, length, language, and any trailer it
   requires or forbids. Say in one line which source you followed.
3. Only when the repository has no convention, write the subject as `type(scope): description`:
   - type is one of feat, fix, docs, refactor, perf, test, build, ci, chore;
   - scope is the main package or area touched; leave it out when there is none;
   - imperative mood, lowercase description, at most 72 characters, no trailing period.
4. Add a body only when the subject cannot carry the change: a blank line, then one line
   per change. Say why when the diff does not show it.
5. Show the message and ask before committing. Once confirmed, run `git commit -F -` with
   the message on stdin.

Examples, for a repository without a convention of its own:

Input: a diff that adds an expiry check to the refresh-token handler in internal/auth.
Output:
fix(auth): reject expired refresh tokens

Input: a diff that changes only README.md, adding a section on installing the shim on macOS.
Output:
docs(readme): document shim installation on macOS

Input: a diff that renames a config field in internal/config, updates its readers in
internal/cli and internal/shim, and adjusts their tests.
Output:
refactor(config): rename profile_dir to profile_path

- config: read profile_path, keeping profile_dir as a deprecated alias
- cli: pass the renamed field to sync and doctor
- shim: look up the profile through profile_path
