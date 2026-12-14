### Permission rules that change sandbox access
Claude Code can apply the following [permission rules](https://code.claude.com/docs/en/permissions.md) from your [settings files](#settings-files-for-sandbox-settings) to sandboxed commands:
* **Domains**: `WebFetch(domain:host)` allow and deny rules. The **Yes, and don't ask again** option on a network prompt adds one of these allow rules.
* **Write paths**: `Edit(path)` allow and deny rules
* **Read paths**: `Read(path)` deny rules
For domains, use an exact host or `*.example.com`, because sandboxing ignores domain wildcards such as `example.*`. For wildcards in paths, check [where wildcards work in sandbox paths](https://code.claude.com/docs/en/settings-reference.md#where-wildcards-work-in-sandbox-paths).
