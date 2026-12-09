# 0004. Store secrets only as references

## Context

An account with `auth = "api-key"` needs a key, and the profile that names it lives in a git
repository that may be shared with a team. squadrn runs next to agent credentials, so a key
written to the profile, to a generated file, to a log or to a command line would be a leak.
Users already keep secrets in a store: `pass`, the macOS Keychain, 1Password, or the
variables a CI system provides.

## Decision

The profile holds a reference to a secret, never its value. Four forms are accepted:

| Reference | Backend | Resolved with |
| --- | --- | --- |
| `pass:openai/acme-ci` | pass | `pass show openai/acme-ci`, first line |
| `keychain:squadrn/openai-acme-ci` | macOS Keychain | `security find-generic-password -s squadrn -a openai-acme-ci -w` |
| `op://Dev/OpenAI CI/credential` | 1Password CLI | `op read "op://Dev/OpenAI CI/credential"` |
| `env:OPENAI_CI_KEY` | environment variable | read the variable |

- A reference is resolved just before use and the value goes straight to the child process
  that needs it, through stdin or that process's environment; never through arguments, a
  temporary file or a log. The value is never stored.
- For a Claude `api-key` account, `sync` sets `apiKeyHelper` to
  `squadrn internal secret-resolve <account>`, so Claude Code asks for the key when it needs
  it ([Settings reference](https://code.claude.com/docs/en/settings-reference.md),
  `apiKeyHelper`). For a Codex `api-key` account, `sqd account login` pipes the value to
  `codex login --with-api-key`.
- A value travels in code as `secret.Value`, which prints `[redacted]` whenever it is
  formatted.
- `sqd secret check` resolves every reference and prints `ok` or `fail`, never a value.
- squadrn does not create or rotate secrets; that belongs to the user and their store.

## Consequences

- The profile can be shared and reviewed without exposing keys (INV-6).
- Each machine needs access to the store the references name; a reference that does not
  resolve fails `secret check` and `account add`, not a session halfway through.
- A new backend implements the resolver interface; callers do not change.
- `doctor` checks only that a secret exists and never resolves it (ADR 0023).
- ADR 0019 refines this: stricter reference forms checked when the profile loads, how
  `Value` hides its bytes, the output of `secret check`, and `secret-resolve` writing only to
  a pipe or socket, the one exception INV-6 names.

## Status

Accepted, 2026-12-02, recorded from the design spec.
