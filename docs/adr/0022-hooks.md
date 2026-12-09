# 0022. Hooks: what guard-bash checks, how the gate picks and stops its command

## Context

`guard-bash` and `gate-typecheck` run at every Bash call and every stop of a Claude Code
session. Their input is written under the model's influence, including through prompt
injection. Building them showed gaps in the spec:

- **`gate.timeout` cannot be the Stop hook's timeout.** The spec says
  `[workspace.<name>.gate].timeout` is the timeout squadrn puts on the Stop hook in
  `hooks.json`. But `hooks.json` is one file per squadrn version:
  `CLAUDE_CODE_PLUGIN_DIRS` points every account at `core/<version>/plugins`
  (`internal/agent/claude/claude.go`), so one file cannot carry a value per workspace.
- **Rules that miss common forms of the commands they target:**
  - `git push origin +main` force-pushes without `-f`.
  - `rm -rf ~/*` and `rm -rf $HOME/` wipe the home folder without matching the target list.
  - `bash <(curl …)`, `bash -c "$(curl …)"` and a here-document fed to a shell run a
    download or a script without a pipe or a `-c` string.
  - `exec`, `nice`, `doas` and `eval` run another command the way the listed wrappers do.
  - `grep TOKEN < .env` reads a secret file through a redirection.
  - `export` without arguments prints the same as `export -p`.
- **Rules that block ordinary work.** `dd of=/dev/null`, used to measure speed, writes to
  no device.
- **Undefined behavior:**
  - Logging: the spec says an unparsable command passes "and is logged", yet also that
    hooks write no file and squadrn writes no log file.
  - What the gate does when its command times out or cannot start.
  - Where the lockfile search stops.
- **Facts checked against the Claude Code docs:**
  - [Hooks](https://code.claude.com/docs/en/hooks.md), "Matcher patterns": the `Bash`
    matcher on `PreToolUse` also matches Monitor commands.
  - Stop hooks: Claude Code caps the continuations a Stop hook can force at eight, and
    `timeout` is in seconds with a default of 600.
  - [Plugin evals](https://code.claude.com/docs/en/plugin-evals.md), "Command options":
    `claude plugin eval` measures the plugin's contribution only with
    `--ablation with-without`.

The owner delegated these decisions on 2026-12-07.

## Decision

1. **Gate timthen SIGKILL after 2 s, and Claude may finish.
2. **Choosing the gate command:**
   - `stop_hook_active` set: Claude may finish without running anything (the spec's rule,
     kept over Claude Code's own cap of eight).
   - Otherwise the workspace is `SQUADRN_WORKSPACE`, else the one that owns `cwd`. Its
     `gate.command` runs with `/bin/sh -c` in `cwd`.
   - Without one, the search goes up from `cwd` to the workspace folder, or to home
     outside workspaces, or to `/` outside home. The first folder holding any lockfile
     decides. Its first preset, in the order of `toolchains.toml`, whose condition holds
     (a JS preset needs a `typecheck` script in `package.json` there) runs as an argument
     list in that folder. None holds: no gate.
   - No profile: the lockfile search alone, as in plugin evals. A broken profile skips the
     gate.
   - A command that cannot start (not on PATH, shell status 126 or 127): Claude may finish.
3. **The gate's answer.** A failing command prints
   `{"decision":"block","reason":…}` and exits 0. The reason is `hook.gate.failed`, plus
   `hook.gate.truncated` when the output was longer than 8 KiB, then the last 8 KiB with
   control characters escaped line by line. A command killed by a signal other than the
   deadline's, such as the OOM killer's, blocks with `hook.gate.signaled`.
4. **guard-bash rules added to the spec's table:**
   - `git push` with a `+refspec` counts as a force push unless `--force-with-lease` is
     given.
   - An `rm` target is compared after dropping a trailing `/*` and trailing `/`. `~/*`,
     `$HOME/`, `${HOME}/*` and `//` therefore match. A quoted `*` or `~` is a plain
     character.
   - `dd` does not block `of=` pointing at `/dev/null`, `/dev/stdout`, `/dev/stderr`,
     `/dev/tty` or `/dev/fd/N`. `N` is digits only, so `/dev/fd/../../../dev/sda` still
     blocks (found by a cross-review).
   - A shell given a process substitution that downloads, or a `-c` string built from a
     download, blocks as a download piped into a shell. So does `source` or `.` given such
     a process substitution.
   - A here-document or here-string fed to a shell is checked as its script.
   - A shell inside a subshell or brace group at the end of the pipe counts, and so does a
     download fed through `<`, a here-string or a here-document.
   - `printenv` with options only blocks.
   - Long options with a separate value are peeled off `sudo` and `xargs`.
   - `exec`, `nice` and `doas` are peeled like the other wrappers. `eval` with literal
     arguments is checked as a script.
   - `export` without arguments blocks like `export -p`.
   - An input redirection (`<`, `<>`) from a file matching `.env*`, `*.pem` or `*.key`
     blocks for any command.
5. **How guard-bash reads a command:**
   - It checks `tool_input.command` whatever the tool is called.
   - Command names are compared by base name after quotes and backslashes are resolved,
     so `/bin/rm`, `\rm`, `"rm"` and `$'\x72m'` are `rm`.
   - Brace groups are expanded as bash does, up to 64 words. `rm -rf {/,x}` matches;
     sequences such as `{1..3}` stay as written.
   - GNU's abbreviations of `--recursive` (`--rec`) count.
   - Statements before a syntax error are still checked, because bash runs the lines
     before the one it cannot parse. Only the rest passes.
6. **Limits.** These block with a reason saying the command cannot be checked:
   - a command over 64 KiB;
   - shells nested more than eight levels deep;
   - a check that outlives the hard deadline (3 s for guard-bash, 5 s for
     guard-workspace).

   A panic, caught on every goroutine, lets the command through for guard-bash and the
   gate. For guard-workspace it blocks with the reason `hook.panic`, as each hook already
   treats its other errors. guard-workspace past its deadline blocks with `hook.too_slow`.
7. **Logging.** No event file. What a hook lets pass and wants to report (unparsable part,
   gate timeout, gate that cannot start, unreadable profile) goes to stderr as an
   `info:` line when `SQUADRN_LOG_LEVEL` is `info` or `debug`. The default `warn` prints
   nothing.
8. **Evals.**
   - `make eval` runs `scripts/eval.sh`. The script renders the plugin with
     `squadrn internal render-plugin --out` and copies `evals/` into it. It then runs
     `claude plugin eval` per alias with `--ablation with-without` and the judge pinned to
     `claude-haiku-5-5`.
   - The graders are deterministic (`regex`, `tool_used`, `file_exists`).
   - Runs grant `Bash(git *)`, `Bash(go *)`, `Bash(rm *)`, `Write` and `Edit`. Each case's
     scaffold writes a minimal profile into the run's home, because guard-workspace blocks
     every prompt on a machine without one.
   - The gate case asks only for an edit, with `Read` and `Edit`. The fix to the vet error
     it never mentions is what tells the arms apart. Only the hook runs `go`. The prompt
     must not forbid other changes: haiku and opus then keep to the prompt over the gate.
     Each run compiles vet into a cold cache, so the case allows 600 s.
9. **New strings:**
   - `hook.bash.*`: the line `blocked by squadrn guard-bash: {reason}`, then the
     sentence `If this is intended, run it yourself in a terminal.`;
   - `hook.gate.failed`, `hook.gate.signaled`, `hook.gate.truncated`;
   - `hook.log.*`, with `hook.log.line` (`info: {line}`);
   - `hook.too_slow`, `hook.panic`;
   - `usage.render_out_missing`, `help.flag.out`.

## Consequences

- **Known gaps of guard-bash**, kept because it is a safety net, not a boundary:
  - arguments that `xargs` reads from stdin;
  - commands built from variables;
  - scripts written to a file and then run;
  - readers outside the list, such as `grep .env`;
  - zsh syntax that bash's parser rejects.
- **Evals on macOS.** The eval sandbox exposes only `/usr/bin/git`, an `xcrun` shim that
  cannot write its cache there, and hides `/usr/local`. So the commit-message case fails on
  macOS and needs Linux, where git runs in the sandbox. Passing the diff in the prompt
  would test a flow users do not run.
- **Behavior on a real machine.** A config file whose `[gate].default_timeout` is invalid
  is now `config.invalid` for every command, as other bad keys are.
- **Tests:**
  - `guard_bash_test.go`: 170 rows, `FuzzGuardBash` (a command that blocks also blocks
    wrapped in `bash -c`), `BenchmarkGuardBash`.
  - `gate_typecheck_test.go`: lockfile choice, a timeout that kills the background child,
    the order of timeouts.
  - `FuzzHookInput` covers the three hooks.
  - Testscripts check exit codes 0 and 2 end to end.
- **Spec sections updated:**
  - the `gate.timeout` key;
  - the gate bullet of "Cấu hình agent theo workspace";
  - "Đầu vào đối kháng";
  - "Mẫu hooks.json";
  - "Quy tắc của guard-bash";
  - the eval command;
  - the plain strings table;
  - the ADR table.
