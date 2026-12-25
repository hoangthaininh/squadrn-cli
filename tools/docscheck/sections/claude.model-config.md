### Model aliases
Use a model alias to select model settings without remembering exact version numbers:
| Model alias | Behavior |
| - | - |
| **`default`** | With the `--model` flag or `/model` command, reverts to the [runtime default for your account](#default-model-setting) |
| **`best`** | Uses the same model as `opus` |
| **`fable`** | Uses the [Fable model for your provider](#fable-alias-resolution) for your hardest and longest-running tasks |
| **`sonnet`** | Uses Sonnet, which suits lighter, well-scoped tasks |
| **`opus`** | Uses Opus, the recommended starting point for most coding and other complex, multi-step work |
| **`haiku`** | Uses the fast and efficient Haiku model for simple tasks |
| **`sonnet[1m]`** | Uses Sonnet with a [1 million token context window](https://platform.claude.com/docs/en/build-with-claude/context-windows#context-window-sizes-by-model) when `sonnet` resolves to Sonnet 4.6. No effect when `sonnet` already resolves to Sonnet 5 or later with its native 1M window |
| **`opus[1m]`** | Uses Opus with a [1 million token context window](https://platform.claude.com/docs/en/build-with-claude/context-windows#context-window-sizes-by-model) for long sessions. No effect when `opus` already resolves to Opus 4.7 or later with its native 1M window |
| **`opusplan`** | Special mode that uses `opus` during plan mode, then switches to `sonnet` for execution |
This table shows which model version each alias gives you on each provider:
| Provider | `opus` | `sonnet` | `haiku` |
| :- | :- | :- | :- |
| Anthropic API | Opus 5.6 | Sonnet 5.6 | Haiku 5.5 |
| [Claude Platform on AWS](https://code.claude.com/docs/en/claude-platform-on-aws.md) | Opus 5.6 | Sonnet 5.6 | Haiku 4.5 |
| [Claude Models on Google Cloud (Anthropic managed)](https://code.claude.com/docs/en/claude-models-on-google-cloud-anthropic-managed.md) | Opus 5.6 | Sonnet 5.6 | Haiku 4.5 |
| Amazon Bedrock, including [Mantle](https://code.claude.com/docs/en/amazon-bedrock.md#use-the-mantle-endpoint) | Opus 5.6 | Sonnet 5.6 | Haiku 4.5 |
| Google Cloud's Agent Platform, Microsoft Foundry | Opus 5.6 | Sonnet 5.6 | Haiku 4.5 |
| [Claude apps gateway](https://code.claude.com/docs/en/claude-apps-gateway) | [Set by the gateway](https://code.claude.com/docs/en/claude-apps-gateway-config.md#which-opus-and-sonnet-versions-developers-get) | [Set by the gateway](https://code.claude.com/docs/en/claude-apps-gateway-config.md#which-opus-and-sonnet-versions-developers-get) | Haiku 4.5 if the gateway offers it. Otherwise, on v2.1.354 or later, the newest Haiku that the gateway offers |
An alias can give you an earlier model version in these cases:
* **Amazon Bedrock**: you use Mantle, or [your region keeps an older version](https://code.claude.com/docs/en/amazon-bedrock.md#when-a-default-model-would-run-outside-your-region)
* **Organization restrictions**: your organization [hasn't allowed the listed version](#organization-model-restrictions)
* **Fast mode**: you saved the `opus` alias and have [fast mode](https://code.claude.com/docs/en/fast-mode.md#opus-5-6-and-fast-mode) on
The `fable` alias gives you Fable 5.2, or Fable 5 in [Claude apps gateway](https://code.claude.com/docs/en/claude-apps-gateway) sessions.
Aliases [update over time](#version-history). To pin a model version, use its full name, such as `claude-opus-5-5`, or set the alias's environment variable, such as `ANTHROPIC_DEFAULT_OPUS_MODEL`.
> [!NOTE]
>
> Use Claude Code v2.1.354 or later with Opus 5.6 and Sonnet 5.6. Run `claude update` to upgrade. For availability under zero data retention, see [Model availability under ZDR](https://code.claude.com/docs/en/zero-data-retention.md#model-availability-under-zdr).
#### Sonnet 4.6 on Pro, Max, and Ultra plans
To keep using Sonnet 4.6 on a Pro, Max, or Ultra plan when you can't select it with `/model`, start a session with `claude --model claude-sonnet-4-6`. Anthropic [removed Sonnet 4.6 from the model list](https://support.claude.com/en/articles/18537562) for these plans on December 17, 2026.
If you saved Sonnet 4.6 as the model in your [user settings](https://code.claude.com/docs/en/settings.md#where-settings-live), Claude Code might change that setting to the `sonnet` alias.
After that change, you see a notice like this one when you next start Claude Code in the terminal:
```text theme={null}
Your default is now Sonnet 5.6, as 4.6 left the model list
```
