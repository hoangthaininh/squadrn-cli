# 0043. A session finds squadrn's folders through its account

## Context

Claude Code's code review eval runs every review as a child Claude Code process with its own
temporary `HOME`. `CLAUDE_CONFIG_DIR` is passed through unchanged, so the review runs on the
session's squadrn account. That account's `settings.json` holds `processWrapper`, so Claude
Code starts every process through `squadrn internal launch`. The launcher built squadrn's
folders from `$HOME`, so it looked for the profile under the temporary home, did not find it,
and stopped every review with `profile.not_found`. Ten of ten reviews failed, before any
model call.

The INV-10 check itself was never the problem. The review's repository lies outside every
workspace, and `CheckSession` lets such a folder through. The launcher failed earlier, while
loading the profile.

The same holds for every command a session runs: the launcher, the core plugin's hooks
(`guard-workspace`, `gate-typecheck`), `statusline`, and `internal secret-resolve` behind
`apiKeyHelper`. Any tool that starts Claude Code with its own `HOME` hits this. Examples are
review and eval runs, parallel-agent runners, dev containers and `sudo -H`.

## Decision

- `sqd sync` writes `<data>/dirs.json` (mode 0600), for example
  `~/.local/share/squadrn/dirs.json`. It records `schema` 1, the home that `~` expands to, and
  the absolute config, data and state folders. Sync rewrites the file when it differs, so a
  change of `SQUADRN_HOME` or `XDG_*_HOME` is picked up on the next sync. Like
  `agent-commands.json`, only squadrn writes it, so it stays out of the manifest.
  `self uninstall` deletes it.
- The four kinds of session command find the folders with `xdg.Session`:
  - If `CLAUDE_CONFIG_DIR` or `CODEX_HOME` has the form `<data>/accounts/<claude|codex>/<name>`,
    and `<data>/dirs.json` passes the checks below, they use the home and folders it records.
    That home also expands `~` in workspace `dir` values.
  - Otherwise they use `$HOME` as before.
  - The file must be a regular file, not a link. It must be owned by the current user, and
    neither group nor others may write it. It must hold schema 1, no unknown keys, and absolute
    clean paths, and its `data` must be that same `<data>`.
- Commands the user types (`sqd sync`, `sqd doctor` and the rest) still resolve from `$HOME`.
- `sqd doctor` warns with the new code `state.anchor_stale` (exit 1 when raised as an error)
  when the file is missing or does not record the current home and folders. The fix is
  `sqd sync`.
- The INV-10 comparison is unchanged. Only the way the profile is found changes, and it is
  derived from the same account that INV-10 compares.

## Rejected

- **Let the launcher pass when no profile is found (fail open).** It breaks INV-10, which
  AGENTS.md never allows.
- **Have the shim export a variable such as `SQUADRN_DIRS`.** Any process can set a variable,
  and it could point at a forged profile. ADR 0036 rejects exactly this kind of claim.
- **Put the folders on the `processWrapper` and hook command lines.** Four writers would change
  (`processWrapper`, `hooks.json`, `statusLine`, `apiKeyHelper`), and so would the launcher
  peeling in INV-8. One file read through the account is smaller.
- **Derive `HOME` by going three levels up from `CLAUDE_CONFIG_DIR`.** It is right only for
  the default XDG layout, and wrong with `SQUADRN_HOME` or `XDG_*_HOME`.

## Consequences

- A review, eval or other tool that changes `HOME` but keeps the account runs under squadrn.
  The launcher and `guard-workspace` still refuse a folder of another workspace, and
  `guard-bash` and the deny rules still apply.
- One more file on disk, and one more line in the first sync plan after an upgrade
  (`+ ~/.local/share/squadrn/dirs.json`). Until that sync, `doctor` shows the warning, and
  sessions with another `HOME` fail as before.
- The threat model is unchanged. A same-user process that could forge `dirs.json` could edit
  the account's `settings.json` or `processWrapper` just as well, and squadrn does not defend
  against same-user processes.

## Status

Accepted.
