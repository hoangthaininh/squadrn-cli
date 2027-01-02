### Credentials hidden by default
On macOS, Linux, and WSL2, the sandbox hides these credential locations from sandboxed commands by default. This includes sandboxed commands on [self-hosted runners](https://code.claude.com/docs/en/self-hosted-environments). Requires Claude Code v2.1.341 or later. [Some Claude Desktop sessions](#hidden-credentials-in-claude-desktop) leave these locations readable.
| Credentials | Hidden location |
| :- | :- |
| SSH | `~/.ssh` except `known_hosts`, `allowed_signers`, and up to 100 `*.pub` files |
| AWS | `~/.aws` |
| Google Cloud | `~/.config/gcloud` |
| Azure | `~/.azure` |
| Okta | `~/.okta` |
| Vault | `~/.vault-token` |
| Terraform | `~/.terraform.d/credentials.tfrc.json` and `~/.terraformrc` |
| GnuPG | `~/.gnupg` |
| Claude Code | Its sign-in token files |
> [!WARNING]
>
> The list applies only to sandboxed commands. Claude's Read tool, unsandboxed retries, and [other things that run outside the sandbox](#what-runs-outside-the-sandbox) can still read these locations. To block the Read tool, add a [deny rule](https://code.claude.com/docs/en/permissions.md) such as `Read(~/.aws/**)`.
>
> The list doesn't apply if you [disable filesystem isolation](https://code.claude.com/docs/en/settings-reference.md#sandbox-filesystem-disabled), or on Linux and WSL2 if you set [`CLAUDE_CODE_SUBPROCESS_ENV_SCRUB`](https://code.claude.com/docs/en/env-vars#what-the-subprocess-environment-scrub-removes). A location is also readable if you start Claude Code inside it or grant write access to it, such as with `filesystem.allowWrite` or `--add-dir`. On Linux and WSL2, a command can read a location that's created or replaced after the command started.
Credentials for npm, the GitHub CLI, Git over HTTPS, Docker, and Kubernetes stay readable, because everyday commands use them. Environment variables, the macOS Keychain, API keys saved in `~/.claude.json`, and credentials stored in other locations aren't covered. On WSL2, credentials in your Windows profile also aren't covered. To protect another file or an environment variable, [add your own entry](https://code.claude.com/docs/en/sandbox-setup.md#protect-credentials).
To let sandboxed commands read one location again, add its exact path to [`filesystem.allowRead`](https://code.claude.com/docs/en/settings-reference#sandbox-filesystem-allowread) in your user settings. To turn the whole list off, set [`sandbox.credentials.preset`](https://code.claude.com/docs/en/settings-reference#sandbox-credentials-preset) to `"none"` in the same file. If your organization [restricts `allowRead` to managed settings](https://code.claude.com/docs/en/settings-reference#sandbox-filesystem-allowmanagedreadpathsonly), ask your administrator to make the change. A repository you trust can still read these locations through hooks, MCP servers, and anything else that [runs outside the sandbox](#what-runs-outside-the-sandbox).
