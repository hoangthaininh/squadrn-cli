## Profile configuration file
A profile is a named configuration file that the SDK and the `ant` CLI both read. Profiles let you ship federation parameters with your container image or switch between environments without changing code.
### Configuration directory
The SDK locates the configuration directory in this order:
1. `$ANTHROPIC_CONFIG_DIR`.
2. `~/.config/anthropic` on Linux and macOS.
3. `%APPDATA%\Anthropic` on Windows.
### Active profile
The active profile name resolves in this order:
1. `$ANTHROPIC_PROFILE`.
2. The contents of `<config_dir>/active_config`. `ant profile activate <name>` writes this one-line file. So does `ant auth login` when it names a profile or when the file doesn’t exist yet.
3. The literal name `default`.
Claude Code and the Claude Agent SDK honor this same resolution order, so a federation profile configured here also authenticates those tools without additional setup.
### File layout
| Path | Contents | Sensitivity |
| ----- | ----- | ----- |
| `<config_dir>/configs/<profile>.json` | `version`, the `authentication` block, `organization_id`, `workspace_id`, and `base_url`. | Non-secret. Safe to commit or build into an image. |
| `<config_dir>/credentials/<profile>.json` | `version`, the cached `access_token`, `expires_at`, and (for interactive sign-in) `refresh_token`. | Secret. The SDK writes this file with mode `0600`. |
Both the config file and the credentials file carry a top-level string `version` field in `major.minor` format, such as `"1.0"`. The SDK writes this field automatically. If you omit it when authoring a config by hand, the SDK treats the file as the current version.
### Federation profile example
```json configs/production.json
{
"version": "1.0",
"authentication": {
"type": "oidc_federation",
"federation_rule_id": "fdrl_...",
"service_account_id": "svac_...",
"identity_token": {
"source": "file",
"path": "/var/run/secrets/anthropic.com/token"
}
},
"organization_id": "00000000-0000-0000-0000-000000000000",
"workspace_id": "wrkspc_...",
"base_url": "https://api.anthropic.com"
}
```
If you omit `authentication.identity_token`, the SDK falls back to `ANTHROPIC_IDENTITY_TOKEN_FILE` or `ANTHROPIC_IDENTITY_TOKEN` from the environment.
