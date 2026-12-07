# Handoff: secrets

## Goal
Build the secrets milestone of the spec: `internal/secret` with the four backends (pass,
Keychain, 1Password, env) and a `Value` type that redacts itself, `sqd secret check`, and
the hidden `squadrn internal secret-resolve <account>` that feeds Claude Code's
`apiKeyHelper`. Next milestone: sync.

## Allowed files
internal/secret/**, internal/cli/{secret,secret_test,internal,root,workspace}.go,
internal/msg/catalog.go, internal/ui/printer.go, internal/profile/validate_test.go,
testdata/script/{secret_*,help_layout}.txtar, docs/spec.md, docs/adr/0019-secrets.md,
HANDOFF.md.

## Decisions and reasons
Delegated by the owner on 2026-12-07 and recorded in ADR 0019 (observable):
- Backends are files in package `secret`, not subpackages: `For` must import them and they
  need `Ref` and `Value`, an import cycle. A program backend is data (name, args, first line).
- `Value` keeps its bytes behind a closure; `fmt`'s bad-verb path follows pointers and
  printed the bytes of a `*[]byte`. It implements `Format`, `GoString`, `MarshalText`,
  `LogValue`; `Wipe` zeroes the bytes for every copy.
- Reference forms are checked when the profile loads: `pass:` relative, no `.`/`..`/empty
  part, no leading `-`; `keychain:<service>/<account>`; `op://` with 3 or 4 parts; `env:`
  a portable name. Names may hold plain spaces, not at their ends. No control characters.
- `secret check`: one `ok`/`fail` line per account with a typed reason, a summary that
  counts distinct references, exit 3 on any failure, one `secret.unresolved` per failing
  reference in JSON; a shared reference is resolved once.
- `secret-resolve` writes only to a pipe or socket; a terminal or a file is `usage.invalid`
  (exit 2). INV-6 names this stdout as its one exception.
- New strings: `usage.no_secret`, `usage.secret_not_pipe`, `usage.missing_account` and their
  reasons, `secret.progress`, `secret.check_line`, `secret.reason.*`; `secret.check_*`
  rows in the plain strings table.

Decided and recorded (no observable change):
- A backend runs with this process's environment, stdin `/dev/null`, stderr discarded;
  30 s timeout, 1 MiB output cap, `WaitDelay` 1 s so a daemonized child holding stdout does
  not hang the resolve once the program has exited successfully.
- The output buffer zeroes every array it outgrows and the overflow scratch array, and the
  resolver zeroes it once the value is copied out.
- Typed errors (`secret.Error{Ref, Backend, Program, Reason}` with `ErrNotInstalled`,
  `ErrTimeout`, `ErrEmpty`, `ErrUnset`, `ErrTooLarge`, `ErrInterrupted`, `*ExitError`);
  `cli` maps them to catalog sentences, so no backend text reaches the user.
- `secret.unresolved` writes `sqd secret check` in its Run line directly instead of a
  `{check_command}` placeholder.
- `nameArg` and the new `accountArg` share `oneArg`.
- `ui.Printer.Line` prints a plain stdout line, skipped in JSON and quiet mode.

## Done and not done
Done: everything in the milestone row; both testscripts
(`secret_check_never_prints_values.txtar`, `secret_resolve_writes_only_to_a_pipe.txtar`);
the code review focused on leak paths and its fixes.
Not done: sync writing `apiKeyHelper` into account settings, which belongs to the next milestone.

## Verification
- `make check` (darwin/amd64): `0 issues.`, `No vulnerabilities found.`, all 14 packages `ok`.
- `make cover`: secret 98.5%, hook 100.0%, profile 98.0%, shim 92.1%, state 89.0%, xdg
  96.9%, total 95.1%.
- Unit tests use shell fakes for `pass`, `security`, `op` on a private `PATH`; testscripts put
  fakes in `$WORK/fake` ahead of `/usr/bin`. No test reads the machine's real store.
- Leak checks: a `Value` printed with eleven verbs, bare, behind a pointer, in exported,
  unexported, slice and map holders, through JSON and two `slog` handlers, shows only
  `[redacted]`; testscripts grep stdout, stderr, backend argv and every file under `$HOME`
  for the sentinel; `FuzzRefValid`.
- Claude Code 2.1.337 end to end, fake key `sk-test-fake-1234` in `env:`, local HTTP
  capture server as `ANTHROPIC_BASE_URL`: `apiKeyHelper` set to
  `squadrn internal secret-resolve ci-env` sends `x-api-key` and `authorization: Bearer`
  with the key, rerun after the pipe-only change. No token spent.
- On a real pty (`script -q`), `secret-resolve` exits 2 with
  `refusing to write a secret anywhere but a pipe` and no value; a redirect to a file is
  refused the same way in the testscript.

- Real backends on macOS (pass 1.7.4 with a throwaway GnuPG home and store, `security` with a
  fake item in the login keychain, removed afterwards; `op` not installed): two accounts
  sharing a pass reference and two sharing a Keychain reference ran each program once; a
  missing pass entry shows `pass exited with status 1` with pass's own stderr hidden; `op`
  shows `op is not installed`; summary `2 of 4`, exit 3, two errors in JSON;
  `secret-resolve` through a pipe gives 18 and 22 bytes, the first line of the pass entry
  and the Keychain value, without a newline; no value in stdout, stderr, JSON or argv.

## To check on a real machine (secrets)
- 1Password: `op read` on a signed-in account, and an `op` that needs sign-in fails with a
  reason, not a hang (30 s cap).
- A Keychain item whose access list does not include `security`: the macOS prompt appears
  once per shared reference.
- `apiKeyHelper` through the absolute path that sync will write.

## Risks for review
- A profile with a reference the new forms reject now fails to load with
  `profile.invalid`, where before it failed only when the secret was needed.
- `secret-resolve` refuses anything but a pipe or socket; an `apiKeyHelper` runner that
  hands a file or a pty would break. Claude Code 2.1.337 uses a pipe.
- The `Run:` line of a `secret-resolve` usage error points at
  `sqd internal secret-resolve --help`, a hidden command.

## Carried over from shim and workspace: to check on a real machine
- `guard-workspace` in a session dispatched with `@<repo>` from the agent view screen.
- Whether a real Claude self-update works from a squadrn account folder (`claude doctor`
  reports `install method: unknown` there); needs a signed-in account.
- A nested agent that the workspace does not allow (codex started from a Claude session in a
  Claude-only workspace) runs with the default account, because the depth variable is set.
- `ANTHROPIC_CONFIG_DIR` is honored by Claude Code (already in the spec's list).
- `CLAUDE_CODE_PLUGIN_DIRS` with two folders on the minimum version, once the adapter
  milestone sets the version range (2.1.337 checked).
- `processWrapper` pointing at `squadrn internal launch` (written by sync, next milestone).
- `unshare -n` needs `sudo` on Ubuntu 24.04 runners; the job uses it.

## Carried over: open from the self-review (spec behavior; propose before changing)
- Unpack does not repair a damaged `core/<version>` (folder present without `plugins`, or
  `plugins` without `squadrn-core`), and crashed `.sqd-unpack-*` folders stay; sync can
  clean both.

## Carried over: risks for review
- The shim stops on a broken profile in every workspace and outside them; a typo in the
  profile blocks `claude` until fixed or `SQUADRN_DISABLE=1`.
- Benchmarks on shared CI runners are noisy; the gate needs significance and +20%.
- `workspace_path_case_and_symlink.txtar` checks another spelling only on macOS.
