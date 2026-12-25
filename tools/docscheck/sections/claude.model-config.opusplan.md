### `opusplan` model setting
The `opusplan` model alias provides an automated hybrid approach:
* **In plan mode**: uses `opus` for complex reasoning and architecture decisions
* **In execution mode**: automatically switches to `sonnet` for code generation and implementation
To request the [1M context window](#extended-context) where `opus` and `sonnet` don't have it by default, [set the model](#setting-your-model) to `opusplan[1m]`, for example with `/model opusplan[1m]`.
On the Anthropic API and [Claude Platform on AWS](https://code.claude.com/docs/en/claude-platform-on-aws.md), if the [`availableModels` setting](#restrict-model-selection) blocks the version you would plan with, plan mode uses a different model:
* **`opusplan`**: the newest allowed Opus version, such as Opus 4.6 with `["sonnet", "claude-opus-4-6"]`, as long as the list also allows your default Sonnet version. If no version qualifies, plan mode uses Sonnet.
* **`haiku`, which uses Sonnet in plan mode**: the newest allowed Sonnet version, as long as the `haiku` alias itself is allowed. If no version qualifies, plan mode uses Haiku.
On Amazon Bedrock, Google Cloud's Agent Platform, Microsoft Foundry, and Mantle, plan mode stays on the session's model if you [pinned](#pin-models-for-third-party-deployments) the blocked version.
