### `sandbox`
Isolate the Bash commands Claude runs from your filesystem and network with [sandboxing](https://code.claude.com/docs/en/sandboxing.md). Turn the sandbox on with `enabled`, then narrow or widen what sandboxed commands can touch with the `filesystem`, `network`, and `credentials` sub-objects. The sandbox runs on macOS, Linux, and WSL2.
* **Scope**: [`Any file`](#scopes)
* **Type**: object with `enabled`, `failIfUnavailable`, `autoAllowBashIfSandboxed`, `excludedCommands`, `allowUnsandboxedCommands`, `enableWeakerNestedSandbox`, `enableWeakerNetworkIsolation`, `allowAppleEvents`, `allowNestedUserNamespaces`, `bwrapPath`, `socatPath`, `ignoreViolations`, and `ripgrep`, plus the `filesystem`, `network`, and `credentials` objects
* **Default**: unset, so Claude Code runs commands without a sandbox
This turns the sandbox on, skips most permission prompts for sandboxed commands, and runs `docker compose` outside the sandbox. It also opens two extra write paths, hides your PostgreSQL password file, and pre-allows GitHub and npm:
```json settings.json theme={null}
{
"sandbox": {
"enabled": true,
"autoAllowBashIfSandboxed": true,
"excludedCommands": ["docker compose *"],
"filesystem": {
"allowWrite": ["/tmp/build", "~/.kube"],
"denyRead": ["~/.pgpass"]
},
"network": {
"allowedDomains": ["github.com", "*.npmjs.org"]
}
}
}
```
If you set the `enabled` or `failIfUnavailable` key in managed settings, the managed value applies. Claude Code merges array keys across the settings scopes the session loads, so a developer can append entries; see [Limit which sandbox settings developers can change](https://code.claude.com/docs/en/sandbox-admin-config.md#keep-developers-from-widening-the-policy) for the managed-only locks. To require Bash sandboxing for an organization, see [Deploy a Bash sandboxing policy](https://code.claude.com/docs/en/sandbox-admin-config.md#enforce-sandboxing-with-managed-settings).
