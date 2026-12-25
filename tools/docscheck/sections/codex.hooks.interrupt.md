### Interrupt
`Interrupt` runs when you interrupt an active turn on the main thread. Use it
to record the interruption or clean up work started by a hook. It doesn't run
for idle threads or subagents, and any configured `matcher` is ignored.
In addition to [Common input fields](#common-input-fields), the event includes
`turn_id`, the interrupted turn's id, and `permission_mode`.
Command hooks default to a one-second timeout. Configured timeouts are
limited to one through three seconds. Hook output can't prevent the
interruption or restart the turn. Exit `0` with no output, or return JSON with
an optional `systemMessage` to surface a warning. Plain text output is invalid
for this event.
```json
{ "systemMessage": "Saved the interrupted turn to the local audit log." }
```
