# 0050. `sqd doctor` notes a company LLM gateway sign-in

## Context

From Claude Code v2.1.347, an organization can sign its users in to its LLM gateway with
their company account, through the managed setting `inferenceIdpOidc`. That sign-in
replaces every credential source from `ANTHROPIC_AUTH_TOKEN` to the subscription login;
only the cloud provider variables stay above it (Claude Code docs, Authentication,
"Authentication precedence"; LLM gateway rollout, "Set up sign-in with company accounts").
On such a machine every squadrn account goes through the gateway, and squadrn cannot keep
them apart. A user would see each account report the same sign-in with no reason given.

## Decision

- `sqd doctor` adds one machine line at level `info` (area `claude`, no code) when Claude
  Code's managed settings files set `inferenceIdpOidc`:
  `managed settings sign you in to your company's LLM gateway, so every account goes through it`.
- It reads `managed-settings.json` and the `*.json` files of `managed-settings.d/` in the
  system folder of the OS (Claude Code docs, Managed settings, "Where each mechanism stores
  the policy"): `/Library/Application Support/ClaudeCode` on macOS, `/etc/claude-code` on
  Linux and WSL, `C:\Program Files\ClaudeCode` on Windows. Hidden files and other names are
  skipped, as Claude Code skips them.
- It looks only at whether the top-level key is there and not `null`. No value is decoded,
  printed or stored.
- It is info, not a warning: the setting belongs to the organization, and nothing in
  squadrn fixes it. `sqd doctor` keeps exiting 0 for it.
- docscheck tracks the two doc sections it relies on: `claude.managed-settings.files` and
  `claude.gateway-sign-in`.

## Consequences

- A user on a gateway machine learns why the accounts look alike.
- An MDM policy (macOS managed preferences, the Windows registry) or server-managed settings
  can hold the key too, and squadrn does not read them: there the line does not appear.
  Reading them needs a plist or registry reader for one info line.

## Rejected

- **A warning.** It would make `sqd doctor` exit 3 on every such machine for something the
  user cannot change.
- **Refusing to sync.** The accounts still work; they only stop being separate.

## Status

Accepted.
