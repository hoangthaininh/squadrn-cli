### Startup settings
These settings control how the VS Code extension starts Claude Code:
| Setting | Default | Description |
| :- | :- | :- |
| `environmentVariables` | `[]` | Set environment variables for chat panel sessions, as a list of objects with `name` and `value` fields |
| `usePythonEnvironment` | `true` | Activate the workspace's Python environment when running Claude. Requires the Python extension. |
| `disableLoginPrompt` | `false` | Skip authentication prompts (for third-party provider setups) |
| `claudeProcessWrapper` | - | Executable used to launch the Claude process. The bundled binary path is passed as the first argument when present. Set this to a separately installed `claude` binary if the extension build doesn't include one for your platform. |
If you set the [`CLAUDE_CONFIG_DIR`](https://code.claude.com/docs/en/env-vars) variable in the `environmentVariables` setting, use an absolute path. The extension doesn't expand `~` and ignores a relative value.
#### Run your own Claude Code binary
To run your own `claude` binary in the chat panel when the VS Code extension bundles one, set `claudeProcessWrapper` to a binary from Claude Code v2.1.339 or later. Setting it also changes other behavior. For example, conversations can start in a different [permission mode](https://code.claude.com/docs/en/permission-modes.md#switch-permission-modes), and [terminal and tab access](https://code.claude.com/docs/en/vs-code-troubleshooting.md#troubleshoot-access-to-your-terminal-and-tabs) is unavailable.
An earlier binary reads the bundled binary path as a prompt and can fail with `unknown option` errors. To use an earlier binary on macOS or Linux, set `claudeProcessWrapper` to an executable shell script that drops its first argument and passes the rest to that binary.
