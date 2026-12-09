# 0017. The workspace guard hook ships before the hooks milestone

## Context

ADR 0016 moved INV-10 from the launcher to the `guard-workspace` hook on
`UserPromptSubmit`. It left the hook to the hooks milestone. Until then, a background
session dispatched into another workspace has no guard at all. The spec also gives the
rendering of `hooks.json` to sync, which comes three milestones later. Without a rendered
`hooks.json`, a hook written now would never run. The owner approved both changes on
2026-12-05, together with item 10 of ADR 0015.

## Decision

1. **`guard-workspace` ships now, alone.**
   - New package `internal/hook`. It holds only `guard-workspace`.
   - New hidden command `squadrn internal hook <name>`.
   - `guard-bash` and `gate-typecheck` stay in the hooks milestone.
   - The core plugin's `hooks/hooks.json.tmpl` lists only `UserPromptSubmit` until then.
2. **The shim renders `hooks.json` when it unpacks `core/<version>`.**
   - Every `.tmpl` file of the embedded plugin is rendered under its name without `.tmpl`.
     The template itself is not written.
   - `{{.Binary}}` is shell-quoted and escaped for a JSON string.
   - The binary is the `squadrn` on `PATH` when it is the running binary, the stable path
     the spec asks for (sync, step 1).
   - Otherwise it is the running binary with links resolved. The shim runs under a link
     named `claude`, and that link would start the shim, not the hook.
   - Sync will later write the same file for each account.
   - Every hook command first checks that the binary is executable. If it is not, the
     command prints `hook.binary_missing` and exits 2. Claude Code 2.1.337 treats an exit
     code 2 whose stderr is the shell's own `No such file or directory` as a failed hook,
     and lets the prompt through. With squadrn's sentence on stderr, it blocks.
   - A binary path that is not absolute fails the unpack with `state.core_missing`, so a
     hook that can never run is not left in the version folder.
3. **What the hook does with what it cannot check.**
   - Input that is not JSON, or larger than 1 MiB, lets the prompt through. This is the
     spec's rule for every hook.
   - A missing `HOME`, or a profile that is missing or invalid, blocks the prompt. This is
     the shim's rule from ADR 0015, item 3: without the profile, nothing can tell which
     workspace the folder belongs to.
   - A hook name the binary does not know blocks the prompt with `internal.unexpected`. The
     plugin and the binary come from the same version, so an unknown name means a broken
     install, and a guard must not go silent.
   - A block writes the three parts of the error to stderr: what, why, and `Run:`.
4. **ADR 0015, item 10, is confirmed.** In every branch, the shim removes its own folder
   from `PATH` and sets `SQUADRN_SHIM_DEPTH`.

## Consequences

- Checked on macOS with Claude Code 2.1.337, using a test account that is not signed in,
  with the API pointed at a closed port:
  - `claude -p` in another workspace's folder is blocked before any request.
  - A background session dispatched into another workspace is blocked too, and it runs in
    a spare process of a service started from the first workspace.
  - Claude Code prints `UserPromptSubmit operation blocked by hook:`, the reason, `This
    hook comes from the squadrn-core@inline plugin.`, and the original prompt.
  - In the session's own workspace, the prompt goes through.
  - With the binary moved away, `cmd || exit 2` let the prompt through. The check described
    in decision 2 blocks it, and shows `squadrn hook cannot run, <path> is missing`.
- Every prompt of a squadrn session starts one hook process. `make latency` measures it:
  a median of 9.1 ms on an Intel Mac, within the spec's 10 ms budget.
- A `core/<version>` folder unpacked by an earlier build of the same version has no
  `hooks.json`. Only development builds share a version string. The shim does not repair
  that folder, as before: removing it is enough.
- The spec's hook contract becomes `Run(ctx, name, in, getenv)`. The hook resolves the
  workspace from `cwd` itself, which is the point of this hook. The hooks milestone keeps
  this signature.
- Spec sections updated:
  - the `internal/hook` contract;
  - the core plugin text and the `hooks.json` sample note;
  - shim step 1 (`hooks.json`) and the unpacking text;
  - the implementation plan (the shim work holds `guard-workspace`, the hooks work the other two);
  - the ADR table.
