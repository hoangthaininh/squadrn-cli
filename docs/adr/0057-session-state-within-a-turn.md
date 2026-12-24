# 0057. A session stays `working` until its turn really ends

## Context

`sqd ps` showed `idle` for sessions that were still working (ADR 0047), in two cases:

- **Compaction.** Claude Code fires `SessionStart` with `source` `compact` after an automatic or
  manual compaction (Hooks reference, "SessionStart"), and an automatic one often comes in the
  middle of a turn. `track-session` took every `SessionStart` for a new session waiting for its
  first prompt.
- **A blocked `Stop`.** When a `Stop` hook blocks, as `gate-typecheck` does while the gate fails,
  Claude goes on with the turn, but `track-session` had already recorded `idle`.

`PostToolUse` only left `waiting`, so the wrong `idle` stayed until the next prompt.

## Decision

- `SessionStart` with `source` `compact` does not change the state.
- `PostToolUse` moves `idle` to `working`, as it does `waiting`, unless the event comes from a
  subagent (`agent_id` is set; Hooks reference, "Common input fields"): a background subagent
  runs tools after the main turn ended.

Nothing else of ADR 0047 changes: not the states, the file or the output of `sqd ps`.

## Consequences

- After a blocked `Stop` the session shows `idle` until Claude's next tool call, usually seconds.
- The hooks run in the background, so a `PostToolUse` that is recorded after the `Stop` of its
  turn leaves `working`; the `idle_prompt` notification corrects it about a minute later.
- Observable: the `STATE` column and the `state` field of `sqd ps`. Tests:
  `TestApply_FollowsTheTurn`, `TestTrackSession_RecordsTheStateAndNoPrompt`.

## Rejected

- **A matcher on `SessionStart` that leaves `compact` out.** The hook would not see the event, but
  the rule would live in `hooks.json`, away from the other transitions and their tests.
- **Letting `gate-typecheck` record the state when it blocks.** Users have `Stop` hooks of their
  own, which squadrn does not see.

## Status

Accepted. Changes the state rules of ADR 0047.
