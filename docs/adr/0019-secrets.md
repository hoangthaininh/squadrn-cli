# 0019. Secrets: package layout, redaction, reference forms and the two commands

## Context

The secrets milestone adds `internal/secret` with four backends, `sqd secret check` and
`squadrn internal secret-resolve`. Building it showed five points where the spec could not
be followed as written, contradicted itself, or left an observable behavior open:

- **Package layout.** The spec puts the backends in subpackages. But `secret.For` must
  import them, and they need `secret.Ref` and `secret.Value`, so the layout is an import
  cycle.
- **Redaction.** `Value` with `String()` alone does not cover `%#v`. It also does not cover
  a `Value` inside an unexported struct field: `fmt` prints such fields by reflection,
  without calling any method. A test showed that even a pointer leaks: a wrong verb such as
  `%s` goes to `fmt`'s `badVerb`, which follows the pointer and prints the bytes.
- **Reference forms.** `Valid` accepted references no backend can read:
  - `keychain:squadrn`, without an account part;
  - `pass:-c`, which `pass` reads as a flag;
  - `pass:../x`, outside the store.

  It also rejected the spec's own 1Password example, `op://Dev/OpenAI CI/credential`,
  because the name holds a space.
- **Output of `secret check`.** The spec says only "ok or fail per reference".
- **`secret-resolve`.**
  - The spec says it refuses a terminal, but names no error code. A redirect to a file is
    just as bad: the key stays on disk.
  - INV-6 says no value appears on stdout, yet printing the value on stdout is this
    command's whole job.

The owner delegated these decisions on 2026-12-07.

## Decision

1. **The backends are files in package `secret`:** `ref.go` holds the reference forms and
   the program of each backend; `resolver.go` holds `For`, the env and program resolvers
   and the program runner. A program backend is data: a program name, its arguments, and
   whether only the first line counts. A fifth backend is one more entry, not one more
   package.
2. **`Value` keeps its bytes behind a closure.** `fmt` prints a func as an address at every
   depth and for every verb. `Value` also implements `Format`, `GoString`, `MarshalText`
   and `LogValue`, so every fmt verb, JSON, text encoders and `slog` print `[redacted]`.
   `Wipe` zeroes the bytes for every copy. The test prints a `Value` with eleven verbs,
   bare, behind a pointer, and inside exported, unexported, slice and map holders, and
   through JSON and two `slog` handlers.
3. **Reference forms, checked when the profile loads:**
   - `pass:<path>`: a relative path, with no empty, `.` or `..` part, not starting
     with `-`.
   - `keychain:<service>/<account>`: both parts non-empty; the account may hold `/`.
   - `op://<vault>/<item>/[<section>/]<field>`, as 1Password writes its secret references.
   - Names in `pass:`, `keychain:` and `op://` may hold plain spaces, but not at their ends:
     Keychain items and pass entries are often named that way, and `pass` and `security`
     get each name as one argument, never through a shell.
   - `env:<NAME>`: a portable variable name.
   - No reference holds control characters. The profile message lists the four forms.
4. **`secret check`:**
   - one `ok` or `fail` line per account, with the account column aligned;
   - a failure gives a reason taken from the kind of error: `pass exited with status 1`,
     `op is not installed`, `the value is empty`, `CI_KEY is not set`;
   - then a summary line that counts references, not accounts: a reference two accounts
     share and that failed counts once;
   - exit 3 when anything failed;
   - JSON follows the spec, with one `secret.unresolved` error per failing reference;
   - a reference shared by several accounts is resolved once, so a password or biometric
     prompt appears once.
5. **`secret-resolve` writes only to a pipe or a socket**, which is how `apiKeyHelper`
   reads it. A terminal or a file is refused with `usage.invalid` (exit 2): the first would
   show the key and keep it in the scrollback, the second would keep it on disk. The reason
   names `sqd secret check`, the safe way to test a reference. The command prints the value
   with no newline. A missing account name gets its own sentence, `missing account name`.
6. **INV-6 names its one exception:** the stdout of `secret-resolve` when it is a pipe,
   which is how the key reaches `apiKeyHelper`.

## Consequences

- No backend output can reach the user:
  - a backend runs with this process's environment, an empty stdin, and its stderr
    discarded;
  - errors are typed (`secret.Error` with `ErrNotInstalled`, `ErrTimeout`, `ErrEmpty`,
    `ErrUnset`, `ErrTooLarge`, `ErrInterrupted` for a program killed by a signal,
    `*ExitError`), and `cli` turns them into catalog sentences;
  - the program's stdout buffer, and every smaller buffer it outgrew, is zeroed once the
    value is copied out;
  - a backend that leaves a child holding stdout open, as a daemon would, is not waited for
    past one second once the program itself has exited.
- A profile holding a reference that the new forms reject now fails to load with
  `profile.invalid`. Before, it failed only when the secret was needed.
- Verified on Claude Code 2.1.337, with a fake key and a local HTTP server standing in for
  the API:
  - `apiKeyHelper` set to `squadrn internal secret-resolve <account>` makes Claude Code
    send the value as `X-Api-Key` and `Authorization: Bearer`, as the docs say;
  - on a real pty the command refuses with exit 2 and prints no value; the testscript checks
    the same for a redirect to a file;
  - the stdout Claude Code gives `apiKeyHelper` is a socket (a socketpair), not a pipe, so
    the check must accept sockets. A cross-review suggested pipes only; that would refuse
    Claude Code itself. Accepting sockets is not a hole: whoever can run `secret-resolve`
    can already run the backend program, and the check only guards against a key shown on
    a screen or left in a file by mistake.
- Checked on macOS with the real `pass` (throwaway GnuPG home and store) and `security` (a
  fake login-keychain item, removed afterwards): a reference shared by two accounts runs
  its program once, and nothing a backend prints reaches the user.
- Spec sections updated:
  - the code layout and the `secret` contract;
  - the INV-6 row;
  - "Kho bí mật": reference forms, how backends run, `secret check`, `secret-resolve`
    and the `apiKeyHelper` facts;
  - the plain strings table;
  - the ADR table.
