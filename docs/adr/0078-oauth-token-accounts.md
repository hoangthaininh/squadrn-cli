# 0078. A Claude account may sign in with a token from setup-token

## Context

A login made with `claude auth login` ends after a few weeks, and using Claude Code does not extend it
(Authentication, "Check when a stored login ends"). With six accounts in a pool that is a browser sign-in every few
days. `claude setup-token` prints a token that lasts one year, for `CLAUDE_CODE_OAUTH_TOKEN` (Authentication,
"Generate a long-lived token"). squadrn unsets that variable for every account, so the token could not be used.

What the docs say, read on 2026-12-31:

- **Order.** The token ranks below `apiKeyHelper` and above the login kept in the account's folder (Authentication,
  "Authentication precedence").
- **Limits.** It opens no Remote Control session, loads no claude.ai connector and is not read with `--bare`. When it
  expires or is revoked, requests fail until it is replaced (Errors, "Login expired").
- **Terms.** Legal and compliance, "Authentication and credential use", lets people sign in to the unmodified binary with
  their own subscription. It also says that developers may not "collect, store, or intermediate Claude.ai credentials or
  session tokens", and its exception for secrets managers names API keys, not this token.

What was tried on Claude Code 2.1.352, with fake tokens, throwaway folders and no network:

- `claude auth status` says `oauth_token` and `loginExpiresAt: null`, with no email, organization or plan. It says
  `loggedIn: true` for any value, so it does not tell whether a token works.
- The background service, its helpers and its spare sessions inherit the token of the process that started the service.
  When the service was started without one, a session sent to it from a shell that has the token shows `Auth token: none`.

## Decision

- **`auth = "oauth-token"`,** for Claude accounts, named after what `claude auth status` reports. `secret` is required:
  `pass:`, `keychain:` or `env:`. `op://` is refused, since `op` may go to the network and the shim and the launcher
  must not (INV-9). `plan` is optional and cannot be `api`.
- **`secret_expires = "2027-12-31"`,** optional, only with this `auth`: the day the token ends, as its owner noted it.
  Nothing else tells. `sqd account add` takes `--expires`.
- **What squadrn may do with the token,** the one exception to ADR 0005: read it from its owner's own secret store, and
  put it in the environment of the official `claude` binary as that starts. It does not create the token, run
  `setup-token`, read `.credentials.json`, keep, print or send the token, or give it to another program.
- **The adapter names the variable and the reference, never the value.** `Env` still unsets `CLAUDE_CODE_OAUTH_TOKEN` for
  every account, so `sqd env`, `sqd which` and doctor cannot show it. The value is read just before `exec`, by the shim,
  the editor wrapper, `sqd run` and `sqd use --continue`, and only when the program is `claude`: Codex never gets it.
- **The launcher reads it only when it is missing.** Normally it is inherited. When it is not, the launcher reads it, for
  at most two seconds and with no password prompt: Claude Code expects a launcher to get to `exec` in about three
  seconds and to leave the terminal and stdin alone (Corporate launcher, "The launcher contract"). A shim inside
  a session does the same with its usual time limit, since Claude Code keeps the token from the commands it runs.
- **Outside every workspace the shim adds nothing** (INV-1), also in a shell that took `sqd env` or in a session that
  went there. `sqd run claude --account <name>` gives the token anywhere.
- **No token, no start.** `auth.token_missing` when it is not there, `secret.unresolved` when it is there and cannot be
  read, both exit 1: the one needs a new token, the other an unlocked store. The login left in the folder is never used instead.
- **Commands that must work without it** get none: `setup-token`, `auth login`, `auth logout`, `update`, `upgrade`, `install`,
  `doctor`, `daemon stop`, `daemon status`, `--version` and `--help`. Otherwise nobody could make a new token, or stop the
  service that holds the old one, once that is gone.
- **`sqd account token <name>`** moves a `subscription` account to a token, and replaces a token, in one command. The
  owner runs `claude setup-token` in another terminal. squadrn opens `pass insert` or `security add-generic-password` on the
  user's terminal, and that program asks for the token: the value never goes through squadrn. Then squadrn shows and
  makes the change to `auth`, `secret` and `secret_expires` in the profile, runs sync, and offers to stop the background
  service, which keeps the old sign-in. A profile that sync would refuse, as one with commits not approved yet, stops the
  command before it asks for a token. Without a terminal, or with `--yes`, the token must be stored already and only the
  profile changes. The edit follows ADR 0065: other lines stay as they are, the result is read back before it is
  written, and a form squadrn does not know is `profile.not_editable`.
- **`sqd account add`** for such an account takes the token the same way, or prints the steps when it cannot ask.
  `sqd account login` only checks that the reference resolves.
- **What is stored must look like a token.** These three commands stop with `auth.token_malformed` for a value under 40
  characters, or with a character that is not visible ASCII, before the profile changes. A password typed at the
  store's prompt would otherwise be sent as the token, and fail with a 401 that does not say why. The error says nothing
  of the value. The docs give no format, so nothing is assumed about how a token begins.
- **`sqd account show`, `account list --status` and doctor** say `OAuth token, not checked`; `state` in `--json` is `unknown`, or
  `signed_out` when the secret is not there, and `expires_at` comes from `secret_expires`. To find out whether another
  source would win, they run `claude auth status` with a placeholder in place of the token.
- **doctor** also looks for the secret without opening it, warns 30 days before `secret_expires`
  (`auth.token_expiring`) and after it (`auth.token_ended`), and warns with `auth.stored_login` about a login still in the
  folder. `sqd sync` and `sqd use` give the same warnings about the token, so nobody learns of it from a failed session.
- **When it has ended,** Claude Code says "Please run /login" (Errors, "OAuth token revoked or expired"). That helps one
  session: the next one gets the same dead token. So the shim warns as a session opens, and the status line, from 7 days
  before the end, names `sqd account token`. The day is a note and may be wrong, so nothing is refused because of it.

## Consequences

- One sign-in a year for each account. Accounts that need Remote Control or connectors stay on `subscription`.
- **A token stored under the wrong account is not noticed.** The status names no email, so `identity` is not compared.
  With accounts of several clients this is the main risk. The docs say that `/status` shows that such a token is in use, not
  whose it is, so the time to check is in the browser, before approving it.
- Starting such an account runs a program, which the shim otherwise never does: its 10 ms budget does not hold for these
  accounts. With `pass`, how often a passphrase is asked is up to `gpg-agent`.
- The token is in the environment of the `claude` process, where programs of the same user can read it, as they
  can the login file on Linux.
- An editor or a shell that starts `claude` without the shim gets no token.
- `--next` and `least-used` work. An account whose status line gives no `rate_limits` ranks among those nothing is known of.
- A squadrn older than this refuses a profile with these values. Update every machine that shares it first.
- Tried with a real token on Linux (docs/verification.md, "Tokens of `claude setup-token`"): sessions and background
  sessions reach a model, the status line has `rate_limits`, and the status names no email. **Not tried:** the macOS
  Keychain, and the day a token ends.

## Rejected

- **squadrn running `claude setup-token` and storing what it prints.** The token would go through squadrn, which is what
  ADR 0005 and the terms rule out.
- **Refusing to start after `secret_expires`.** It is a day somebody typed.

- **The token in `Env`.** `sqd env` and `sqd which --json` print what is in it (INV-6).
- **Reading it in the launcher every time.** One background session may run the launcher three times in a row.
- **`env` in `settings.json`.** It is a file (INV-6).
- **Falling back to the stored login.** The session could run as somebody else without a word.
- **Doctor opening the secret.** It would wait for a passphrase (ADR 0023), and could still not tell whether the token works.
- **The name `setup-token`.** It is the command that makes the token, not how the account is signed in.

## Status

Accepted. Changes ADR 0005 (the one exception above) and ADR 0064 (what is said about an OAuth token). Adds to ADR 0019 and
ADR 0023.
