## Common input fields
Every command hook receives one JSON object on `stdin`.
These are the shared fields you will usually use:
| Field | Type | Meaning |
| ----------------- | ---------------- | ------------------------------------------------------------------- |
| `session_id` | `string` | Current Codex session id. Subagent hooks use the parent session id. |
| `transcript_path` | `string \| null` | Path to the session transcript file, if any |
| `cwd` | `string` | Working directory for the session |
| `hook_event_name` | `string` | Current hook event name |
| `model` | `string` | Codex-specific extension. Active model slug |
Turn-scoped hooks list `turn_id` as a Codex-specific extension in their
event-specific tables.
`SessionStart`, `PreToolUse`, `PermissionRequest`, `PostToolUse`,
`UserPromptSubmit`, `SubagentStart`, `SubagentStop`, `Stop`, and `Interrupt` also include
`permission_mode`, which describes the current permission mode as `default`,
`acceptEdits`, `plan`, `dontAsk`, or `bypassPermissions`.
`transcript_path` points to a chat transcript for convenience, but the
transcript format isn't a stable interface for hooks and may change over time.
If you need the full wire format, see [Schemas](#schemas).
