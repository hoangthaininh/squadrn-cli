### `crossSessionInbound`
Choose what this session does with [messages arriving from your other Claude Code sessions](https://code.claude.com/docs/en/cross-session-messaging.md#control-inbound-messages).
* **Scope**: [`Any file`](#scopes). A project or local value applies only when it's stricter than the value managed settings, the `--settings` flag, or user settings give.
* **Type**: string, one of:
* `"accept"`: Claude Code delivers the message to Claude
* `"hold"`: Claude Code shows a notice for the message without delivering it
* `"refuse"`: Claude Code drops the message
* **Default**: unset, so Claude Code [decides per message](https://code.claude.com/docs/en/cross-session-messaging.md#control-inbound-messages)
```json settings.json theme={null}
{
"crossSessionInbound": "hold"
}
```
The trusted sources are managed settings, the `--settings` flag, and user settings. Claude Code reads them in that order and applies the first value found. `refuse` is stricter than `hold`, and `hold` is stricter than `accept`. When none of the trusted sources sets a value, a project or local `hold` or `refuse` still applies, replacing the per-message default.
Claude Code [warns](https://code.claude.com/docs/en/errors.md#crosssessioninbound-must-be-one-of-accept-hold-refuse) when you set a value it doesn't recognize. While that value is present in a user, project, local, or `--settings` file, Claude Code holds inbound messages, even when a source that takes precedence sets `accept`. A `refuse` that another source sets still applies. Fix or remove the value to clear the hold.
When the unrecognized value is in [managed settings](https://code.claude.com/docs/en/managed-settings.md), Claude Code instead treats it as `refuse` until an administrator fixes it. Before v2.1.248, Claude Code ignored an unrecognized value without warning.
