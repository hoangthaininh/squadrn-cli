# 0005. Never read credentials and never broker sign-in

## Context

squadrn manages several Claude Code and Codex accounts on one machine, so it could be tempted
to copy tokens between account folders, read login state from credential files, or sign in on
the user's behalf. The terms of both vendors rule this out.

[Legal and compliance](https://code.claude.com/docs/en/legal-and-compliance.md) says that
subscription OAuth is for ordinary use of Claude Code and Anthropic's own apps, while anyone
building a product or using the Agent SDK uses an API key; that third parties must not
collect, store or broker claude.ai credentials or session tokens, and sign-in must complete in
Anthropic's own flow; and that each person authenticates with their own account or key, with
no reselling or brokering of Claude use. For automation, Claude Code offers
`claude setup-token` ([Authentication](https://code.claude.com/docs/en/authentication)) and
Codex recommends API keys for programmatic workflows such as CI/CD
([Codex auth](https://learn.chatgpt.com/docs/auth.md)).

## Decision

squadrn only configures and starts the official binaries. It:

- never reads `.credentials.json` or `auth.json`, never copies tokens between folders, never
  calls a model endpoint, and never patches or repackages the agent binary;
- creates each account folder and sets its permissions, but does not open the credential
  files the agent writes inside it;
- signs in by running the official command with the account's environment, attached to the
  user's terminal, without reading its output: `claude auth login` with the account's
  `CLAUDE_CONFIG_DIR` and no `ANTHROPIC_API_KEY`, or `codex login` with its `CODEX_HOME`;
- confirms the result with the agents' own status commands (`claude auth status`,
  `codex login status`), and reports a sign-in method that differs from the profile's `auth`
  as an error (exit 3), since the two methods differ in data policy and billing;
- signs out with `claude auth logout` or `codex logout` in the right folder;
- has no sign-in step for `wif` accounts, which get their identity from the CI job.

The tool's name contains neither vendor's name, and the README states that it is independent.

## Consequences

- One login per account folder, made and kept by the agent itself. On macOS the Keychain item
  is tied to the folder. Two Claude Console logins without an API key cannot be kept apart by
  folder (Authentication); `account add` warns about it (ADR 0024).
- `doctor` checks identity through `claude auth status` and never spends tokens (ADR 0023).
- `statusline` and `which` read only the variables the shim set, never credentials.
- A change in either vendor's terms stays a risk; touching no credentials keeps it small, and
  `tools/docscheck` watches the legal and authentication pages.
- ADR 0024 adds `--console` and `--email <identity>` to `claude auth login`.

## Status

Accepted, 2026-12-02, recorded from the design spec. ADR 0078 makes one exception: the token of an
`oauth-token` account, which its owner made and stored, is read from the owner's secret store into the
environment of the official `claude` binary as that starts.
