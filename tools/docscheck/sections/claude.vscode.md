### Startup settings
These settings control how the VS Code extension starts Claude Code:
| Setting | Default | Description |
| :- | :- | :- |
| `environmentVariables` | `[]` | Set environment variables for chat panel sessions, as a list of objects with `name` and `value` fields |
| `usePythonEnvironment` | `true` | Activate the workspace's Python environment when running Claude. Requires the Python extension. |
| `disableLoginPrompt` | `false` | Skip authentication prompts (for third-party provider setups) |
| `claudeProcessWrapper` | - | Executable used to launch the Claude process. The bundled binary path is passed as an argument when present. Set this to a separately installed `claude` binary if the extension build doesn't include one for your platform. |
If you set the [`CLAUDE_CONFIG_DIR`](https://code.claude.com/docs/en/env-vars) variable in the `environmentVariables` setting, use an absolute path. The extension doesn't expand `~` and ignores a relative value.
