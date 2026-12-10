# 0036. Guard and session hardening

## Context

A review piped hook JSON to `squadrn internal hook guard-bash` and `guard-workspace` and
found commands and sessions that passed when they should not:

- `CheckSession` returned as soon as `SQUADRN_WORKSPACE` named the folder's workspace, so a
  session of `acme-claude` that set `SQUADRN_WORKSPACE=globex` worked in globex (INV-10).
- guard-bash blocked a command between 64 KiB and 1 MiB but let one through when padding
  pushed the input past the 1 MiB read limit, since oversized input followed the fail-open
  policy for unreadable input.
- The first syntax error ended the check. zsh syntax bash rejects (`${(U)x}`, `${x:s/a/b/}`,
  `for ((;;)) { … }`) hid every later statement, and so did an error bash only reports on
  expansion, as `$(( 1 + ))`.
- `git push` long options abbreviated as git accepts them (`--del`, `--mirr`, `--prun`)
  passed, `--force` passed next to `--force-with-lease`, and `-c remote.<x>.mirror=true` or
  `-c remote.<x>.push=+…` made a plain-looking push mirror or force.
- `squadrn internal $s acct` and `… | xargs squadrn internal` ran `secret-resolve` unseen.
- dash, ksh and busybox, the wrappers `builtin`, `stdbuf`, `setsid` and `caffeinate`,
  `eval "$(curl …)"`, `source /dev/stdin <<< "$(curl …)"`, the environment dumps `set`,
  `declare -p`, `typeset -x` and `ps eww`, and secret files read through globs (`cat .en?`)
  or other readers (`tac`, `diff`, `sort`) were not covered.
- guard-workspace let an event without `cwd` pass.
- A session started by the shim from inside another Claude Code session inherited that
  session's variables, also when it ran on another account.
- Repairing the core plugin moved the version folder aside before renaming the new one in;
  a session loading in between found no plugin and ran without hooks.

## Decision

1. **`SQUADRN_WORKSPACE` is a claim, not a credential.** `CheckSession` always requires the
   account that owns `CLAUDE_CONFIG_DIR` to be the Claude account of the folder's workspace;
   the variable, when set, must also name that workspace, since workspaces may share an
   account. Without the variable the rule is unchanged. The launcher and guard-workspace
   share the function. A nested session in the same workspace inherits both variables and
   passes; Codex is not affected, since only Claude Code runs the launcher and the hook.
2. **guard-bash blocks input over 1 MiB** with the new reason `hook.bash.too_large`, as it
   blocks a command over 64 KiB. Input that is not JSON still passes (ADR 0029).
3. **Parse errors do not end the check.** The source is parsed as bash; when bash fails it is
   parsed again as zsh, the shell Claude Code often runs on macOS. When both fail, the
   statements before the error of the dialect that got further are checked, and checking
   resumes after the next run of `;`, `&`, `|` or newline past the error. More than 64 such
   resyncs block with `hook.bash.too_broken`. We chose resync over blocking whenever the
   unparsed rest names a rule's command, because that would block ordinary zsh such as
   `echo ${(U)x}; git status`. Resyncing can land inside a quoted string and over-check
   it; that errs toward blocking, which is the safe side, and happens only in commands
   that are already not valid bash.
4. **git push.** Long options match any unique prefix of git push's options, and `--no-`
   negates, as git's option parser does; an ambiguous prefix is ignored, since git refuses
   it. `--force` or `-f` blocks even with `--force-with-lease`: the lease protects only the
   refs it names, and `--force` applies to every ref pushed, which the guard cannot list.
   A `+refspec` with a lease still passes. `-c remote.<name>.mirror=<true>` and
   `-c remote.<name>.push=:<ref>` count as deleting, `-c remote.<name>.push=+…` as forcing,
   and `-c alias.<name>=<git command>` is expanded once when the subcommand is that alias.
5. **secret-resolve.** Besides a literal `secret-resolve`, squadrn or sqd by any path (or a
   program named by a variable) blocks when a word that cannot be known follows `internal`
   or follows an unknown first word, and squadrn or sqd run by `xargs` blocks unless a
   subcommand other than `internal` is given.
6. **Coverage.** Shells: `dash`, `ksh`, `mksh`, `ash`, and `busybox <applet>`. Wrappers:
   `builtin`, `stdbuf`, `setsid`, `caffeinate`, `busybox`. A shell or `source` reading
   `/dev/stdin`, `/dev/fd/0` or `/proc/self/fd/0` reads its script from stdin, so pipes and
   here-strings of downloads block; `eval` of an argument built from `curl` or `wget`
   blocks. `set` alone, `declare`/`typeset` without names (bare, `-p` or `-x`), and `ps`
   with BSD `e` or macOS `-E` print the environment. More readers (`tac`, `nl`, `rev`,
   `sort`, `uniq`, `cut`, `fold`, `fmt`, `column`, `pr`, `paste`, `comm`, `join`, `diff`,
   `sdiff`, `cmp`, `bat`, `batcat`, `view`, `zcat`, `dd if=`) follow the `.env*`, `*.pem`,
   `*.key` rule, and a glob counts when it matches such a name but no ordinary one
   (`main.go`, `README`, `notes.txt`, `.gitignore`): `.en?` and `*.pem` block, `*` does not.
7. **guard-workspace without `cwd`** checks the folder the hook runs in, which Claude Code
   starts in the session's folder, and blocks with `hook.no_cwd` when that is unknown too.
8. **The shim drops the parent session's variables** when it moves the agent to another
   workspace or Claude account than the inherited `SQUADRN_WORKSPACE` and
   `CLAUDE_CONFIG_DIR`. Per the Claude Code docs, Environment variables
   (https://code.claude.com/docs/en/env-vars.md): `CLAUDECODE` and
   `CLAUDE_CODE_CHILD_SESSION` mark a subprocess Claude Code spawned;
   `CLAUDE_CODE_SESSION_ID` is the parent's session id; `CLAUDE_CODE_BRIDGE_SESSION_ID` its
   Remote Control session; `CLAUDE_CODE_MESSAGING_SOCKET` its inbox socket and
   `CLAUDE_CODE_MESSAGING_TOKEN` the per-session token that proves a sender is the
   session's own child; `CLAUDE_EFFORT` its effort level. The docs say each session exports
   its own socket and token rather than inheriting them, but a child that binds no socket
   would still carry the parent's, so a session on another account could post to the
   parent's inbox as its child. The shim unsets these seven in the environment it execs
   with; `Plan.Vars`, which `sqd which` prints, is unchanged. In the same workspace and
   account they stay, since a nested session there is the parent's on purpose (the docs'
   nested-session behavior, such as not persisting a session started inside another,
   keeps working). `TRACEPARENT` and cloud-session variables are left alone: they carry no
   identity or access.
9. **The core plugin is repaired by one atomic swap**: `renamex_np(RENAME_SWAP)` on macOS,
   `renameat2(RENAME_EXCHANGE)` on Linux, through `golang.org/x/sys/unix`, already in the
   build through `x/term` and now a direct requirement. The new folder and the old trade
   places in one step and the old one is removed. Where the file system cannot swap
   (another OS, some network file systems), the old move-aside path runs. The layout of
   `core/<version>` does not change, so upgrades, sync's cleanup and uninstall are
   unaffected; a symlink swap was rejected because removing `core/<version>` would then
   delete only the link.

## Consequences

- `sqd run claude --account <other>` inside a workspace whose Claude account is not
  `<other>` now gets its prompts blocked by guard-workspace, and the launcher refuses its
  background processes: the environment it produces is the same as the spoof in decision 1.
  It already broke INV-10, which ties a workspace's folders to its own account.
- Commands that are not valid bash or zsh are checked further than before, so a few more
  of them block; valid bash parses as before.
- A guard-bash block on input over 1 MiB is new; Claude Code's own inputs stay far below.
- New detail strings: `hook.bash.too_large`, `hook.bash.too_broken`, `hook.no_cwd`. No new
  error code.
- Spec sections updated: Shim step 5, Launcher step 1, Đầu vào đối kháng, Quy tắc của
  `guard-bash`, the plugin repair paragraph, and the ADR table.

## Status

Accepted.
