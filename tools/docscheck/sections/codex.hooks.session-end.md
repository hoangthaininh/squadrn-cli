### SessionEnd
`SessionEnd` lets you run a command when a session ends, such as saving final
notes or cleaning up files. It runs for the main thread when you archive or
delete a conversation that's still open, when Codex closes normally, or after a
conversation has been idle and isn't open in any connected client for 30
minutes. It won't run for subagents.
Switching away from a conversation or calling `thread/unsubscribe` doesn't end
the session right away, so it won't immediately run `SessionEnd`. Your hook can
still read the session transcript while it runs.
`matcher` filters `reason` for this event. For now, `reason` is always `other`.
You can omit `matcher` or use `other` to run on every `SessionEnd` event.
Fields in addition to [Common input fields](#common-input-fields):
| Field | Type | Meaning |
| -------- | -------- | ------------------------------ |
| `reason` | `string` | Why the session ended: `other` |
For example, a `SessionEnd` command receives:
```json
{
"session_id": "thr_123",
"transcript_path": "/workspace/.codex/rollout.jsonl",
"cwd": "/workspace",
"hook_event_name": "SessionEnd",
"reason": "other"
}
```
`SessionEnd` hooks always run synchronously, even when `async` is `true`. They
are advisory, so their output won't steer Codex or keep the thread open. If a
command times out or exits with an error, Codex reports it as a hook failure.
