### `sandbox.network.allowedDomains`
Pre-allow domains for outbound traffic from sandboxed commands, so the sandbox doesn't prompt for them. Wildcards such as `*.example.com` match subdomains, and an optional `:port` suffix limits an entry to one port. An entry without a port matches every port, so a portless `localhost` or IP entry matches every service there.
A domain entry without a wildcard matches only the exact host it names, so `bitbucket.org` doesn't match `ssh.bitbucket.org`, Bitbucket Cloud's SSH host. To match a domain and its subdomains, list both `example.com` and `*.example.com`. A `*` inside or at the end of a name, as in `example.*`, matches nothing.
* **Scope**: [`Any file`](#scopes), with [limits on project and local settings](https://code.claude.com/docs/en/sandbox-admin-config.md#repository-settings-under-an-admin-required-sandbox). Only managed settings when [`allowManagedDomainsOnly`](#sandbox-network-allowmanageddomainsonly) is set.
* **Type**: array of strings, each a domain, wildcard pattern, or IP literal, with an optional `:port` suffix
* **Default**: unset, so your permission mode decides [what happens to each new host](https://code.claude.com/docs/en/sandbox-reference.md#hosts-outside-your-allowed-domains)
This pre-allows GitHub on every port, every npm subdomain, and one API host on port 443 only:
```json settings.json theme={null}
{
"sandbox": {
"network": {
"allowedDomains": ["github.com", "*.npmjs.org", "api.example.com:443"]
}
}
}
```
Write IPv6 literals bracketed, with an optional port: `"[::1]"` allows every port and `"[::1]:443"` one port. If `claude doctor` reports `Sandbox network domain entries have unreliable spellings`, apply the fix it prints.
