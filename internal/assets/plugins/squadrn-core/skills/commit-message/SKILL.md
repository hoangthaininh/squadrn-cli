---
name: commit-message
description: Writes a Conventional Commits message from the staged diff. Use when the user asks for a commit message or wants to commit staged changes.
disable-model-invocation: true
---

1. Read only the staged changes with `git diff --staged`. Ignore unstaged and untracked
   files. If nothing is staged, say so and stop.
2. Write the subject as `type(scope): description`:
   - type is one of feat, fix, docs, refactor, perf, test, build, ci, chore;
   - scope is the main package or area touched; leave it out when there is none;
   - imperative mood, lowercase description, at most 72 characters, no trailing period.
3. Add a body only when the subject cannot carry the change: a blank line, then one line
   per change. Say why when the diff does not show it.
4. Show the message and ask before committing. Once confirmed, run `git commit -F -` with
   the message on stdin.

Examples:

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
