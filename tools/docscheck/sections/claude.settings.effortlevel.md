### `effortLevel`
Set a default [effort level](https://code.claude.com/docs/en/model-config.md#adjust-effort-level) for models you haven't saved a level for. Lower levels are faster and cheaper on straightforward tasks, and higher levels reason more deeply on complex problems.
When you run `/effort low`, `medium`, `high`, or `xhigh` in an interactive session on your machine, Claude Code saves the level for the active model under [`modelSettings`](#modelsettings) rather than writing this key. Before v2.1.251, `/effort` wrote this key.
Within the same settings file, Claude Code uses a model's saved level rather than this key. [`modelSettings`](#modelsettings) states the cross-file precedence.
In a session attached to a remote worker, in a `-p` run, and in the Agent SDK, `/effort` applies to that session only. [Adjust effort level](https://code.claude.com/docs/en/model-config.md#adjust-effort-level) lists the interactive picks that also apply to that session only. The message that `/effort` prints says which happened.
* **Scope**: [`Any file`](#scopes)
* **Type**: string, one of:
* `"low"`: the least reasoning, for short, scoped, latency-sensitive tasks that aren't intelligence-sensitive
* `"medium"`: reduces token usage for cost-sensitive work that can trade off some intelligence
* `"high"`: balances token usage and intelligence
* `"xhigh"`: deeper reasoning at higher token spend
* **Default**: unset
* **Per-session overrides**: `--effort` takes precedence over this key for one session, and [`CLAUDE_CODE_EFFORT_LEVEL`](https://code.claude.com/docs/en/env-vars) takes precedence over both
```json settings.json theme={null}
{
"effortLevel": "xhigh"
}
```
To set a default effort level for every model, add the `effortLevel` key to project, local, or managed settings, or to the settings you pass with the `--settings` flag. In your user settings file, `~/.claude/settings.json`, Claude Code ignores this key for Opus 5.5, Sonnet 5.5, Haiku 5.5, Fable 5.2, and newer models.
