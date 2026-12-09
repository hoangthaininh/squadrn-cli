## Credential storage
Use `cli_auth_credentials_store` to control where the Codex CLI stores cached credentials:
```toml
# file | keyring | auto | ephemeral
cli_auth_credentials_store = "keyring"
```
- `file` stores credentials in `auth.json` under `CODEX_HOME` (defaults to `~/.codex`).
- `keyring` stores credentials in your operating system credential store and fails if it is unavailable.
- `auto` uses the OS credential store when available, otherwise falls back to `auth.json`.
- `ephemeral` keeps credentials in memory only for the current process.
See the [configuration reference](https://learn.chatgpt.com/docs/config-file/config-reference) for the complete
`config.toml` schema.
Admins can enforce `cli_auth_credentials_store` and `chatgpt_base_url` through
[local authentication requirements](https://learn.chatgpt.com/docs/enterprise/managed-configuration#manage-authentication-locally).
Users can't override those requirements through `config.toml` or CLI overrides.
If you use file-based storage, treat `~/.codex/auth.json` like a password: it
contains access tokens. Don't commit it, paste it into tickets, or share it in
chat.
