### Interrupt
Runs when an interrupt ends Claude's turn in the main conversation, such as when you press `Esc`. Use it to log an interrupted turn or clean up after one. Apart from [`terminalSequence`](#emit-terminal-notifications), Claude Code ignores the hook's output and exit code.
Requires Claude Code v2.1.335 or later.
This entry in `.claude/settings.json` uses [jq](https://jqlang.org/) to log interrupts whose [source](#interrupt-input) is `user`:
```json theme={null}
{
"hooks": {
"Interrupt": [
{
"matcher": "user",
"hooks": [
{ "type": "command", "command": "jq -c '{source, reason}' >> ~/claude-interrupts.log" }
]
}
]
}
}
```
To test the hook, press `Esc` while Claude is responding. The hook appends `{"source":"user","reason":"stop"}` to `~/claude-interrupts.log`. To log the other sources too, remove `matcher`.
You can send your next prompt while the hook runs. Its default [`timeout`](#timeouts) is 30 seconds. The hook doesn't run while Claude Code is exiting, or when you interrupt the turn by [sending queued messages](https://code.claude.com/docs/en/interactive-mode.md#when-claude-code-sends-what-you-queued) with `Ctrl+Enter`.
#### Interrupt input
In addition to the [common input fields](#common-input-fields), Interrupt hooks receive `source`, `reason`, and optional `via`. To filter, set `matcher` to a `source` value.
| Field | Value | When |
| :- | :- | :- |
| `source` | `user` | A person stops the turn, or the request doesn't say who sent it, such as an Agent SDK `interrupt()` call |
| `source` | `session` | Claude in another session stops the turn |
| `source` | `system` | A hook, plugin, permission check, or service stops the turn, such as a [PermissionRequest hook](#permissionrequest-decision-control) that sets `interrupt` to `true` |
| `reason` | `stop` | `Esc`, `Ctrl+C`, or a stop request arrives while Claude works |
| `reason` | `permission_denied` | A denial ends the turn, including `Esc` at a permission prompt |
| `reason` | `rewind` | You rewind to an earlier message or edit your prompt after Claude declines it |
| `reason` | `other` | Anything else stops the turn |
| `via` | `terminal` | The interrupt comes from the session's own terminal |
| `via` | `client` | The interrupt is a request from an app or service, such as an Agent SDK program |
This example shows the input after you press `Esc` while Claude is responding:
```json theme={null}
{
"session_id": "abc123",
"transcript_path": "/Users/.../.claude/projects/.../00893aaf-19fa-41d2-8238-13269b9b3ca0.jsonl",
"cwd": "/Users/...",
"permission_mode": "default",
"hook_event_name": "Interrupt",
"source": "user",
"reason": "stop",
"via": "terminal"
}
```
