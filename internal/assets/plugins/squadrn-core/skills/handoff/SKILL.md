---
name: handoff
description: Writes HANDOFF.md at the repository root with the goal, allowed files, decisions, progress, verification evidence and open risks. Use when ending or pausing a session, or when handing a task to another session or agent.
disable-model-invocation: true
---

Write HANDOFF.md at the repository root with exactly the six sections below, in this
order, and nothing else. Replace the whole file; it describes the current state, not a log.

- Keep it under 60 lines. Prefer file paths, commands and short facts to prose.
- Mark anything not verified in this session as "not verified".
- Never copy secret values, tokens or credentials into the file.

Template:

```markdown
# Handoff: <task>

## Goal
<What the task delivers and how to tell it is done, in one to three sentences.>

## Allowed files
<Paths or globs this task may change. Anything else needs approval first.>

## Decisions and reasons
- <Decision>: <reason>. <Approved by whom, or "decided alone".>

## Done and not done
Done: <items>.
Not done: <items, each with what blocks it>.

## Verification
- `<command run>`: <the result line it printed>.
- <Check not run yet>: not verified.

## Risks for review
- <What a reviewer should look at first, and why.>
```
