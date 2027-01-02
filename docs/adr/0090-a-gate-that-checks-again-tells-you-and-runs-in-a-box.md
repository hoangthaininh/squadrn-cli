# 0090. A gate that checks again, tells you, and runs in a box

## Context

The gate (ADR 0022, ADR 0029) runs the workspace's check when Claude says it is done. With it, "done" should mean "checked". Today it
does not:

- **It checks once.** Claude is sent back after a failure, and whatever it does then is not checked: `gate-typecheck` lets every stop
  pass that has `stop_hook_active`. That is also true when the hook of another plugin sent Claude back.
- **Nobody hears of it.** When the check still fails, cannot start or runs out of time, the turn ends like any other. Only squadrn's log
  knows.
- **Its command runs with your full access, and Claude can write what it does.** ADR 0029 took the scripts of a repository out of the
  gate for that reason, but `sqd workspace add` still suggests `pnpm typecheck`, a script of `package.json`. No other check is
  better: `cargo check` runs `build.rs`, and every test runner runs the tests Claude wrote. ADR 0088 closed the same way out for commands.

Claude Code lets a Stop hook send Claude back eight times in a row, and starts that count again each time Claude calls a tool
([Hooks](https://code.claude.com/docs/en/hooks.md), "Stop input"). So the cap does not end a loop in which Claude keeps trying.

Tried on 2027-01-02 on Linux with Claude Code 2.1.293 and 2.1.358 and a stand-in for the model; both gave the same results:

| Tried | Result |
| --- | --- |
| A hook that always sends Claude back | Claude Code ends the turn at the ninth stop, and `-p` prints nothing at all |
| A hook that sends Claude back three times, then returns `systemMessage` | the message is on the terminal and in `stream-json`; `-p` prints the answer without it and exits 0 |
| What the hook has in its environment | not the token of an `oauth-token` account, but the key of an API account |

And a check in a box of its own, made with the `bwrap` that Claude Code's sandbox needs too:

| Tried | As today | In the box |
| --- | --- | --- |
| A hostile `npm run typecheck`: write to home, read an SSH key, reach the network, write a Git hook | all four work | none works; it can write in the project |
| Sockets of the machine, such as Docker's | 7 can be reached | none, when `/run` is hidden |
| `go vet`, all tests and the linter of this repository | pass | pass; with a warm cache the longest takes 16.5 s instead of 15.8 s |

## Decision

### Claude is sent back up to three times

- Every stop runs the gate. When the work still fails after three rounds, Claude may stop.
- **It ends earlier when the same failure comes back:** the same output, numbers aside, means another round would cost tokens and change
  nothing. This is also what keeps a question in a project that was broken before from costing three rounds.
- A new prompt starts the count again.
- While a subagent or a workflow of the session still runs in the background, the gate waits for the stop after it.

### You are told

When Claude stops and the work did not pass, Claude Code shows one line:

```text
The gate "pnpm typecheck" still fails after Claude went back 3 times. This work is not checked.
The gate "pnpm typecheck" took longer than 2m0s. This work is not checked.
The gate "pnpm typecheck" could not start. This work is not checked.
The gate "pnpm typecheck" has no sandbox to run in. This work is not checked; see sqd doctor.
```

A gate that passes says nothing. `sqd ps` has a column `GATE` when a listed session has one: `passed`, `failed`, `not run`, or `-`
while a turn runs. With `--json` it is `gate`, `null` without one.

### The gate runs in a box

At `safety = "full"`, on Linux, the command runs in `bwrap`:

- It can write in the repository, or in the session's folder outside one, but not in `.git`, `.claude`, `.mcp.json`, `.vscode` and `.idea`.
  The whole of `.git` is held back, since other files than `hooks` and `config` lead Git to run something. `.git` and `.claude` are held back
  also when they are not there yet, or a check could leave hooks for the next session.
- It has a cache of its own for each workspace. The draft let it write in the user's caches, but programs run code from there: a
  check could leave something for a command outside the box. The first run is slower for it: 18 s instead of 1.3 s here.
- It has no network but a localhost of its own, and none of the machine's sockets.
- It cannot read the sign-in files and keys that Claude Code hides from commands, or those of squadrn's accounts, and the variables with
  a key or token of the account are taken out.

A check that needs Docker, the network or a database gets a new key, which an approval names:

```toml
[workspace.acme.gate]
command = "make integration"
sandbox = false
```

```text
This lets agents do more:
  acme  runs "make integration" when an agent stops, outside the sandbox
```

Without a working `bwrap` the gate does not run, and the line above says so: a check that quietly gets full access is worse than none. `sqd doctor`
names the workspaces when `bwrap` is missing (`workspace.gate_no_sandbox`). At `basic` and `off`, which have no sandbox, the gate runs as today.

**On macOS the gate runs as today, outside a sandbox.** It has no `bwrap`, and nobody has tried its own means on a real Mac with squadrn.
There, and below `full`, `sqd workspace add` no longer suggests the command, and the approval says "outside the sandbox".

## Consequences

- "Done" without that line means the check passed, in workspaces with a gate.
- **A check that fails can cost more:** up to three rounds where there was one. How often a second or third round helps a real model has
  not been measured.
- A gate that reaches the network, such as one that installs packages first, fails after the update until it gets `sandbox = false`. This is a
  breaking change for the changelog.
- A script with `claude -p` still exits 0 and does not see the line. It can read `gate` in `sqd ps --all --json`, or `stream-json`.
- The box stops a check from leaving, not from lying: Claude can still edit the test it has to pass. A command that Claude cannot
  change, such as `tsc --noEmit` with the flags in the profile, is harder to fool than a script.
- Codex sessions have no gate, as today.

## Rejected

- **Sending Claude back until the check passes.** A check that cannot pass, such as one for a missing service, would use up the account.
- **Relying on the cap of Claude Code.** Tool calls start it again, and when it does end a turn of `-p`, the answer is lost.
- **Only dropping the suggestions of package scripts.** The next best command runs code of the project as well.
- **Asking Claude to run the check in its own sandbox.** Then Claude says whether it passed.
- **Exiting `claude -p` with another status.** squadrn hands its process over to Claude Code and is not there when it ends.

## Status

Accepted. Changes part of ADR 0022, ADR 0029 and ADR 0047.
