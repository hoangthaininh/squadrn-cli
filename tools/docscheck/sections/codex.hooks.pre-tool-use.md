### PreToolUse
`PreToolUse` can intercept Bash, file edits performed through `apply_patch`,
MCP tool calls, and other local function tools. See [Tool
coverage](#tool-coverage) for the supported paths and exceptions.
`matcher` is applied to `tool_name` and matcher aliases. For file edits through
`apply_patch`, `matcher` values can use `apply_patch`, `Edit`, or `Write`; hook input
still reports `tool_name: "apply_patch"`.
Fields in addition to [Common input fields](#common-input-fields):
| Field | Type | Meaning |
| ------------- | ------------ | -------------------------------------------------------------------------------------------------------------------------------- |
| `turn_id` | `string` | Codex-specific extension. Active Codex turn id |
| `tool_name` | `string` | Canonical hook tool name, such as `Bash`, `apply_patch`, or an MCP name like `mcp__fs__read` |
| `tool_use_id` | `string` | Tool-call id for this invocation |
| `tool_input` | `JSON value` | Tool-specific input. `Bash` and `apply_patch` use `tool_input.command`. MCP and other local function tools send their arguments. |
Plain text on `stdout` is ignored.
JSON on `stdout` can use `systemMessage`. To deny a supported tool call, return
this hook-specific shape:
```json
{
"hookSpecificOutput": {
"hookEventName": "PreToolUse",
"permissionDecision": "deny",
"permissionDecisionReason": "Destructive command blocked by hook."
}
}
```
Codex also accepts this older block shape:
```json
{
"decision": "block",
"reason": "Destructive command blocked by hook."
}
```
You can also use exit code `2` and write the blocking reason to `stderr`.
To add model-visible context without blocking, return
`hookSpecificOutput.additionalContext`:
```json
{
"hookSpecificOutput": {
"hookEventName": "PreToolUse",
"additionalContext": "The pending command touches generated files."
}
}
```
To rewrite a supported tool call without blocking, return
`permissionDecision: "allow"` with `updatedInput`:
```json
{
"hookSpecificOutput": {
"hookEventName": "PreToolUse",
"permissionDecision": "allow",
"updatedInput": {
"command": "echo rewritten"
}
}
}
```
For Bash commands and `apply_patch`, `updatedInput` must include a string
`command` field. For MCP and other local function tools, `updatedInput` is the
replacement arguments object. Return `updatedInput` only with
`permissionDecision: "allow"`; other `updatedInput` shapes are reported as
errors.
`permissionDecision: "ask"`, legacy `decision: "approve"`, `continue: false`,
`stopReason`, and `suppressOutput` are parsed but not supported yet. Codex marks
the hook run as failed, reports the error, and continues the tool call.
