### `isolatePeerMachines`
Require your explicit approval before Claude's `SendMessage` reaches one of your sessions beyond this machine; see [Require approval for cross-machine messages](https://code.claude.com/docs/en/cross-session-messaging.md#require-approval-for-cross-machine-messages). The approval prompt appears even in [`bypassPermissions` mode](https://code.claude.com/docs/en/permission-modes#skip-all-checks-with-bypasspermissions-mode).
* **Scope**: [`Any file`](#scopes). A `true` from any scope applies, so a checked-in project file can turn the requirement on but not off.
* **Type**: Boolean
* `true`: Claude Code asks for your approval before Claude's `SendMessage` reaches one of your sessions beyond this machine
* `false`: cross-machine messages don't prompt
* **Default**: unset, so cross-machine messages don't prompt
```json settings.json theme={null}
{
"isolatePeerMachines": true
}
```
The cross-machine `SendMessage` approval requires Claude Code v2.1.224 or later.
