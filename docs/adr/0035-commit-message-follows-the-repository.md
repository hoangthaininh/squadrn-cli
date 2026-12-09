# 0035. The commit-message skill follows the repository's convention

## Context

The core plugin's `commit-message` skill wrote every subject as Conventional Commits. squadrn
loads the plugin into every Claude Code session, so the skill ran in client repositories that
have their own convention, such as a ticket prefix or sentence-case subjects, and wrote
messages that broke it. Its description, "Use when the user asks for a commit message",
read as a trigger for the model, while `disable-model-invocation: true` means only the user
starts it with `/commit-message`.

## Decision

- The skill looks for the repository's convention first: commit rules in `CLAUDE.md`,
  `AGENTS.md` or a `CONTRIBUTING.md`, a commitlint config, a `.gitmessage` template, then the
  shared pattern of the last 20 subjects in `git log`. It follows what it finds and says which
  source it used.
- Conventional Commits, with the same rules and three examples as before, is the fallback for
  a repository without a convention.
- The description says what the skill does for the user who picks it from the menu, not when
  the model should load it. The frontmatter keys are unchanged (`name`, `description`,
  `disable-model-invocation`; Skills, "Frontmatter reference").

## Consequences

- In a repository with its own convention, the message matches it.
- The eval `commit-message-conventional` still expects a Conventional Commits subject: its
  fixture's only commit is `feat(auth): …`, so the log pattern and the fallback agree.
- The spec's frontmatter and body description of the skill change with it.

## Status

Accepted.
