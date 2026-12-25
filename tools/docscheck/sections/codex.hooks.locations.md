## Where Codex looks for hooks
Local Codex looks for `hooks.json` in the locations below. In each directory,
you can also declare hooks inline under `[hooks]` in `config.toml`.
| Scope | `hooks.json` location |
| ------------------------ | --------------------------------------- |
| System (macOS and Linux) | `/etc/codex/hooks.json` |
| System (Windows) | `%ProgramData%\OpenAI\Codex\hooks.json` |
| User | `$CODEX_HOME/hooks.json` |
| Trusted project | `.codex/hooks.json` |
If `CODEX_HOME` is unset, the user file is `~/.codex/hooks.json` on macOS and
Linux and `%USERPROFILE%\.codex\hooks.json` on Windows.
Codex discovers a standalone `hooks.json` without a sibling `config.toml` or a
reference in `requirements.toml`. If you move or remove the system file, Codex
skips that source the next time it loads hooks. Use file and directory
permissions to control who can edit or move it. Administrators can also declare
hooks directly in [`requirements.toml`](#managed-hooks-in-local-codex).
Codex checks `.codex` directories from the project root to the working directory
and loads hooks only from trusted project layers. In a linked Git worktree, a
project layer can read hooks from the corresponding directory in the main
checkout. User and system hooks can still load in untrusted projects.
Enabled plugins can also supply [bundled hooks](#plugin-bundled-hooks) through
their manifest or, by default, `hooks/hooks.json` in the plugin root. See [Build
plugins](https://developers.openai.com/plugins/build/plugins#bundled-mcp-servers-and-lifecycle-hooks) for the
plugin packaging rules.
Codex combines matching hooks across sources. If two files register the same
command for an event, Codex can run it twice when that event occurs. When a
layer declares hooks in both `hooks.json` and `config.toml`, Codex loads both
and warns at startup. Prefer one format per layer.
