# 0016. Workspace isolation in a hook, and the subcommand rule, after real-machine checks

## Context

The shim and launcher assumptions were checked on macOS 15.8.3 with Claude Code 2.1.337
and codex-cli 0.171.0 (`docs/verification.md`). Five of the seven held. Two did not:

- **The launcher cannot enforce INV-10.** Claude Code runs `processWrapper` for the
  background service, with `$HOME` as the working directory, and for pre-started "spare"
  session processes, which run in `/tmp/cc-daemon-<uid>/<id>/spare`. A spare is given the
  session's directory only when it is claimed, after the launcher has exec'd. A background
  session dispatched into another workspace on the same account started without any
  refusal. The launcher never saw the session's directory.
- **The subcommand lists are out of date, and the help-cache rule is wrong for Codex.**
  - `claude --help` lists `accept-program`, which compat does not know.
  - `codex --help` lists many subcommands compat does not know. Among them, `exec`,
    `review`, `resume` and `fork` open sessions. Treating every cached subcommand as
    non-session would drop the workspace's `-c model=...` for those four.
  - Descriptions in the Commands section wrap onto further lines, so a naive parser reads
    words such as `the` as commands.

The docs confirm the way out:
- A `UserPromptSubmit` hook can block a prompt with exit code 2, or with
  `"decision": "block"`, and the reason is shown to the user.
- Its input carries `cwd`.
- It runs with Claude Code's environment, so it sees `SQUADRN_WORKSPACE` and
  `CLAUDE_CONFIG_DIR`.
- It also fires for messages from other sessions (Hooks).

`SessionStart` cannot block. The owner approved the proposals on 2026-12-05.

## Decision

1. **INV-10 is enforced by a core plugin hook, `guard-workspace`, on `UserPromptSubmit`.**
   - It resolves the workspace of `cwd` and compares it with the session's workspace by the
     launcher's rule: `SQUADRN_WORKSPACE`, or, when unset, the account owning
     `CLAUDE_CONFIG_DIR`.
   - On a mismatch it blocks the prompt with exit code 2 and the `launch.wrong_workspace`
     sentence.
   - The launcher and the hook share one matching function.
   - A session opened in the wrong workspace can start, but no prompt reaches the model.
2. **The launcher stays,** as an early refusal for processes that start in their own
   directory, and to keep `processWrapper` covering every process. It is no longer the
   guarantee of INV-10.
3. **`processWrapper` is a string.** The docs parse the value as an argument list. A path
   with spaces is written as a JSON array inside the string (Corporate launcher).
4. **Compat gains a `session` list.**
   - Codex: `exec`, `review`, `resume`, `fork`, `agents`. Claude: empty, because Claude
     opens sessions with flags and prompts.
   - The shim decides in this order: `session` inserts, `non_session` keeps, the help cache
     keeps, anything else is a prompt and inserts.
   - The non-session lists add `accept-program` for Claude and, for Codex, `app`,
     `app-server`, `remote-control`, `sandbox`, `debug`, `apply`, `queue`, `archive`,
     `unarchive`, `delete`, `migrate-rollouts`, `migrate-nfs-db`, `cloud`, `exec-server`
     and `help`.
   - The sync parser of the Commands section takes a name only from lines indented at the
     command-name column.

## Consequences

- INV-10 now depends on the core plugin being loaded in the session. It is loaded through
  `CLAUDE_CODE_PLUGIN_DIRS`, which the background service inherits from the shim. A user
  who disables the plugin also disables the guard. `doctor` can report that later.
- `launch.wrong_workspace` is raised by two callers. Its message and exit code are
  unchanged; for the hook, the exit code is the hook's 2.
- Codex sessions opened with `exec`, `review`, `resume`, `fork` or `agents` keep the
  workspace model even once sync writes the help cache.
- Implementation:
  - the hook arrives with the hooks milestone;
  - the compat lists and the shim's decision order are a small change to
    `internal/compat` and `internal/shim`, made separately;
  - `launch_refuses_cross_workspace.txtar` stays for the launcher's early refusal.
- Still to check on a real machine: the hook blocks the first prompt of `claude --bg`, and
  runs in agent view sessions. `claude doctor` reports `install method: unknown` in a new
  account folder; whether self-update depends on it.
- Spec sections updated:
  - the launcher section and the INV-10 row;
  - the core plugin (hook count, `hooks.json` sample, hook table);
  - the exploitation matrix row;
  - the `launch.wrong_workspace` row;
  - shim step 5 (lists and decision order);
  - the verification list;
  - the ADR table.
