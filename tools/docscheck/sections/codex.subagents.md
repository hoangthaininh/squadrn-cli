## Custom agents
Codex ships with built-in agents:
- `default`: general-purpose fallback agent.
- `worker`: execution-focused agent for implementation and fixes.
- `explorer`: read-heavy codebase exploration agent.
To define your own custom agents, add standalone TOML files under
`~/.codex/agents/` for personal agents or `.codex/agents/` for project-scoped
agents.
Each file defines one custom agent. Custom agents can change model settings and
instructions or disable supported capabilities. They inherit the parent's
permissions, provider, and MCP servers; a custom agent file can't override those
settings.
Every standalone custom agent file must define:
- `name`
- `description`
- `developer_instructions`
If a custom agent file sets `model` or `model_reasoning_effort`, the value in
the file takes precedence. Before applying the file, Codex resolves each setting
from an explicit spawn value, then the corresponding `[agents]` default, then
the parent's value. If an explicit spawn request or an `[agents]` default
selects a model and neither supplies a reasoning effort, Codex uses
that model's default effort. A custom agent file that sets only `model`
preserves this previously resolved effort. Set `model_reasoning_effort` in the
file too if the selected model doesn't support that effort or you want a
different one. Skills inherit from the parent, and a custom agent can disable
individual skills with `skills.config`.
### Global settings
Global subagent settings still live under `[agents]` in your [configuration](https://learn.chatgpt.com/docs/config-file/config-basic#configuration-precedence).
| Field | Type | Required | Purpose |
| ------------------------------------------- | ------- | :------: | ------------------------------------------------------------------- |
| `agents.enabled` | boolean | No | Enable or disable multi-agent tools. |
| `agents.max_concurrent_threads_per_session` | number | No | Cap concurrently open spawned-agent threads, excluding the primary. |
| `agents.default_subagent_model` | string | No | Set the default model for spawned agents. |
| `agents.default_subagent_reasoning_effort` | string | No | Set the default reasoning effort for spawned agents. |
| `agents.interrupt_message` | boolean | No | Record a model-visible message when an agent turn is interrupted. |
**Notes:**
- `agents.enabled` defaults to `true`. Set it to `false` to disable multi-agent tools.
- When you leave `agents.max_concurrent_threads_per_session` unset, Codex chooses the default. Existing configurations can keep using `agents.max_threads` as a legacy alias.
- Explicit spawn values override `agents.default_subagent_model` and `agents.default_subagent_reasoning_effort`.
- `agents.interrupt_message` defaults to `true`. Set it to `false` to omit the model-visible interruption message from the agent's context.
- If a custom agent name matches a built-in agent such as `explorer`, your custom agent takes precedence.
### Custom agent file schema
| Field | Type | Required | Purpose |
| ------------------------ | ------ | :------: | --------------------------------------------------------------- |
| `name` | string | Yes | Agent name Codex uses when spawning or referring to this agent. |
| `description` | string | Yes | Human-facing guidance for when Codex should use this agent. |
| `developer_instructions` | string | Yes | Core instructions that define the agent's behavior. |
Use `model`, `model_reasoning_effort`, `model_reasoning_summary`, and
`model_verbosity` to customize model behavior.
See the [configuration reference](https://learn.chatgpt.com/docs/config-file/config-reference) for their
accepted values.
To reduce a custom agent's capabilities, set supported feature keys to `false`:
`features.shell_tool`, `features.apps`, `features.plugins`,
`features.memories`, or `features.request_permissions_tool`. Disable individual
skills with `skills.config` or bundled skills with
`skills.bundled.enabled = false`. Set `skills.include_instructions = false` to
omit the automatic skills instructions block. Managed requirements still apply.
Other session settings, including `sandbox_mode`, `approval_policy`,
`model_provider`, and `mcp_servers`, don't override the parent configuration
when placed in a custom agent file. The service tier also follows the root
session's preference. Configure MCP servers in the parent session so the agent
can use them.
Codex identifies the custom agent by its `name` field. Matching the filename to
the agent name is the simplest convention, but the `name` field is the source
of truth.
### Example custom agents
The best custom agents are narrow and opinionated. Give each one clear job, a
tool surface that matches that job, and instructions that keep it from
drifting into adjacent work.
The reviewer and browser debugger examples use Sol in the app or CLI. For a
custom agent you also run in the IDE extension, choose a `model` available in
each client, such as `gpt-6.1-sol`.
#### Example 1: PR review
This pattern splits review across three focused custom agents:
- `pr_explorer` maps the codebase and gathers evidence.
- `reviewer` looks for correctness, security, and test risks.
- `docs_researcher` checks framework or API documentation through a dedicated MCP server.
Project config (`.codex/config.toml`):
```toml
[agents]
max_concurrent_threads_per_session = 8
[mcp_servers.openaiDeveloperDocs]
url = "https://developers.openai.com/mcp"
```
`.codex/agents/pr-explorer.toml`:
```toml
name = "pr_explorer"
description = "Read-only codebase explorer for gathering evidence before changes are proposed."
model = "gpt-6-luna"
model_reasoning_effort = "high"
developer_instructions = """
Stay in exploration mode.
Do not edit files.
Trace the real execution path, cite files and symbols, and avoid proposing fixes unless the parent agent asks for them.
Prefer fast search and targeted file reads over broad scans.
"""
```
`.codex/agents/reviewer.toml`:
```toml
name = "reviewer"
description = "PR reviewer focused on correctness, security, and missing tests."
model = "gpt-6.2-sol"
model_reasoning_effort = "medium"
developer_instructions = """
Review code like an owner.
Do not edit files.
Prioritize correctness, security, behavior regressions, and missing test coverage.
Lead with concrete findings, include reproduction steps when possible, and avoid style-only comments unless they hide a real bug.
"""
```
`.codex/agents/docs-researcher.toml`:
```toml
name = "docs_researcher"
description = "Documentation specialist that uses the docs MCP server to verify APIs and framework behavior."
model = "gpt-6-luna"
model_reasoning_effort = "high"
developer_instructions = """
Use the docs MCP server to confirm APIs, options, and version-specific behavior.
Return concise answers with links or exact references when available.
Do not make code changes.
"""
```
This setup works well for prompts like:
```text
Review this branch against main. Have pr_explorer map the affected code paths, reviewer find real risks, and docs_researcher verify the framework APIs that the patch relies on.
```
#### Example 2: Frontend integration debugging
This pattern is useful for UI regressions, flaky browser flows, or integration bugs that cross application code and the running product.
Project config (`.codex/config.toml`):
```toml
[agents]
max_concurrent_threads_per_session = 6
[mcp_servers.chrome_devtools]
url = "http://localhost:3000/mcp"
startup_timeout_sec = 20
```
`.codex/agents/code-mapper.toml`:
```toml
name = "code_mapper"
description = "Read-only codebase explorer for locating the relevant frontend and backend code paths."
model = "gpt-6-luna"
model_reasoning_effort = "high"
developer_instructions = """
Map the code that owns the failing UI flow.
Do not edit files.
Identify entry points, state transitions, and likely files before the worker starts editing.
"""
```
`.codex/agents/browser-debugger.toml`:
```toml
name = "browser_debugger"
description = "UI debugger that uses browser tooling to reproduce issues and capture evidence."
model = "gpt-6.2-sol"
model_reasoning_effort = "medium"
developer_instructions = """
Reproduce the issue in the browser, capture exact steps, and report what the UI actually does.
Use browser tooling for screenshots, console output, and network evidence.
Do not edit application code.
"""
```
`.codex/agents/ui-fixer.toml`:
```toml
name = "ui_fixer"
description = "Implementation-focused agent for small, targeted fixes after the issue is understood."
model = "gpt-6-luna"
model_reasoning_effort = "high"
developer_instructions = """
Own the fix once the issue is reproduced.
Make the smallest defensible change, keep unrelated files untouched, and validate only the behavior you changed.
"""
[[skills.config]]
path = "/Users/me/.agents/skills/docs-editor/SKILL.md"
enabled = false
```
This setup works well for prompts like:
```text
Investigate why the settings modal fails to save. Have browser_debugger reproduce it, code_mapper trace the responsible code path, and ui_fixer implement the smallest fix once the failure mode is clear.
```
</ContentModeSwitch>
