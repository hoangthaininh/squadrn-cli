## Built-in subagents
Claude Code includes built-in subagents that Claude automatically uses when appropriate. Each inherits the parent conversation's permission rules; most run with a restricted tool set.
Explore and Plan start without your CLAUDE.md files and the git status snapshot to keep research fast and inexpensive. For the full breakdown of what reaches a subagent, see [what loads at startup](#what-loads-at-startup).
> [tab] Explore
>
> A fast agent optimized for searching and analyzing codebases.
>
> * **Model**: the [parent conversation's](#which-model-a-nested-subagent-runs-on) model. When the parent conversation runs Fable, Explore runs on Opus or stays on Fable, based on how you connect.
> * With a Claude subscription, an Anthropic Console account, or an [LLM gateway](https://code.claude.com/docs/en/llm-gateway) reached through `ANTHROPIC_BASE_URL`, Explore runs on the Opus model that the [`opus` alias](https://code.claude.com/docs/en/model-config#model-aliases) resolves to.
> * On Amazon Bedrock, Google Cloud's Agent Platform, Microsoft Foundry, [Claude Platform on AWS](https://code.claude.com/docs/en/claude-platform-on-aws.md), or a [Claude apps gateway](https://code.claude.com/docs/en/claude-apps-gateway), Explore stays on Fable.
> * **Tools**: includes Bash and MCP tools; excludes Edit, Write, and NotebookEdit
> * **Purpose**: file discovery, code search, codebase exploration
>
> A [user or project subagent](#choose-the-subagent-scope) named `Explore` overrides the built-in and keeps its own `model` field, so define one with `model: haiku` to run exploration on a lower-cost model. On a self-hosted runner with [`--trust-workspace false`](https://code.claude.com/docs/en/self-hosted-environments-reference#runner-cli-flags), Claude Code v2.1.349 and later ignore a project subagent that has a built-in name. To force one model onto every subagent, Explore included, see [Run every subagent on one model](#run-every-subagent-on-one-model).
>
> Claude delegates to Explore when it needs to search or understand a codebase without making changes. This keeps exploration results out of your main conversation context.
>
> When invoking Explore, Claude specifies a thoroughness level: **quick** for targeted lookups, **medium** for balanced exploration, or **very thorough** for comprehensive analysis.
> [tab] Plan
>
> A planning agent Claude can use during [plan mode](https://code.claude.com/docs/en/permission-modes.md#analyze-before-you-edit-with-plan-mode) to design an implementation.
>
> * **Model**: inherits from the [parent conversation](#which-model-a-nested-subagent-runs-on), unless you set `CLAUDE_CODE_SUBAGENT_MODEL` and [force it onto every subagent](#run-every-subagent-on-one-model)
> * **Tools**: includes Bash and MCP tools; excludes Edit, Write, and NotebookEdit
> * **Purpose**: designing implementation plans
> [tab] General-purpose
>
> A capable agent for complex, multi-step tasks that require both exploration and action.
>
> * **Model**: the parent conversation's model by default, following the [model order](#choose-a-model)
> * **Tools**: every tool [available to subagents](#available-tools)
> * **Purpose**: complex research, multi-step operations, code modifications
>
> Claude delegates to general-purpose when the task requires both exploration and modification, complex reasoning to interpret results, or multiple dependent steps.
> [tab] Other
>
> Claude Code includes additional helper agents for specific tasks.
>
> | Agent | Model | When Claude uses it |
> | :- | :- | :- |
> | claude | None of its own; follows the [model order](#choose-a-model) when Claude spawns it as a subagent | When a task doesn't fit a more specialized agent. A catch-all with every tool [available to subagents](#available-tools). Also the default agent for a dispatched [background session](https://code.claude.com/docs/en/agent-view.md); [which permission mode it starts in](https://code.claude.com/docs/en/agent-view.md#permission-mode-model-and-effort) depends on how the session was started |
> | statusline-setup | Sonnet | When you run `/statusline` to configure your status line |
> | claude-code-guide | Haiku. The agent can switch if the [default Haiku](https://code.claude.com/docs/en/model-config.md#model-aliases) isn't available in your cloud provider account or [LLM gateway](https://code.claude.com/docs/en/llm-gateway) and you haven't [pinned one](https://code.claude.com/docs/en/model-config.md#pin-models-for-third-party-deployments). It can then use the [`CLAUDE_CODE_SUBAGENT_MODEL`](#choose-a-model) variable's value, or else your conversation's model | When you ask questions about Claude Code features |
> | web-fetch | Haiku, or the model of the conversation that starts it [when it can't use Haiku](https://code.claude.com/docs/en/tools-reference.md#which-model-the-web-fetch-subagent-runs-on) | When Claude reads a web page in a [session that uses this subagent](https://code.claude.com/docs/en/tools-reference.md#web-fetch-subagent) |
Built-in subagents are registered by default in interactive sessions. You can restrict them with a deny rule or an environment variable:
* To stop Claude from starting a specific built-in subagent with the [Agent tool](https://code.claude.com/docs/en/tools-reference.md#agent-tool-behavior), add a deny rule as shown in [Disable specific subagents](#disable-specific-subagents).
* To stop Claude from starting any subagent with the Agent tool, add the tool name `Agent` to the [`permissions.deny`](https://code.claude.com/docs/en/permissions#tool-specific-permission-rules) array.
* To remove only the built-in `Explore` and `Plan` subagents, set [`CLAUDE_CODE_DISABLE_EXPLORE_PLAN_AGENTS=1`](https://code.claude.com/docs/en/env-vars). Claude reads and explores files directly instead of delegating to them. Requires Claude Code v2.1.198 or later.
* In [non-interactive mode](https://code.claude.com/docs/en/headless.md) and the [Agent SDK](https://code.claude.com/docs/en/agent-sdk/overview.md), set [`CLAUDE_AGENT_SDK_DISABLE_BUILTIN_AGENTS=1`](https://code.claude.com/docs/en/env-vars) to remove all built-in types and supply only your own.
An Agent tool call that omits `subagent_type` fails with [`subagent_type is required`](https://code.claude.com/docs/en/errors#subagent-type-is-required) when the session has no `general-purpose` subagent to fall back on.
Beyond these built-in subagents, you can create your own with custom prompts, tool restrictions, permission modes, hooks, and skills.
