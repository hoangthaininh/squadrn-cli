# 0055. Doctor does not check PATH inside a shim session

## Context

`sqd doctor` checks that `claude` and `codex` on `PATH` are squadrn's shims, and fails with
`shim.not_first` (or `shim.missing`) otherwise (ADR 0023, ADR 0031). The shim, before it
runs the agent, takes its own folder off `PATH` and sets `SQUADRN_SHIM_DEPTH` in every branch,
so a version manager's shim that looks `claude` up again cannot reach it forever (INV-8).

Every command run inside such a session inherits that `PATH`: the agent's own tool calls,
and a shell the session opens. A user who asked the agent to run `sqd doctor` got
`fail shim claude on PATH is /usr/bin/claude, not the squadrn shim` on a machine whose shell
was set up correctly: a new shell resolved `claude` to the shim. Following the fix line
(add the `PATH` line to the startup file) changed nothing, since the line was already there.

## Decision

- When `SQUADRN_SHIM_DEPTH` is set, an agent that does not resolve to the shim folder is not a
  problem: doctor prints one info line for those agents, `doctor.shim.in_session`
  (`claude not checked: this session's PATH leaves out ~/.local/share/squadrn/shims; run sqd
  doctor in a new shell`), with no code and no effect on the exit status.
- An agent that does resolve to the shim folder (a shell in the session that sourced its
  startup file again) still gets the `ok` line, as outside a session.
- Outside a session nothing changes.

## Consequences

- Inside a session doctor cannot tell whether the user's shell is set up; the info line says
  where to check. The shim ran, so the shell that started the session reached it, unless the
  session was started with `sqd run` or the shim's full path.
- Observable: a new info line and string, and `doctor` no longer exits 3 for this reason
  inside a session. Test: `TestRun_ShimInsideSession`.

## Rejected

- **Reading the login shell's `PATH`** (`$SHELL -lic 'echo $PATH'`). It runs the user's
  startup files from doctor, which can be slow, print, or prompt, and still may not match the
  terminal the user opens.
- **Putting the shim folder back on `PATH` inside sessions.** INV-8 needs it gone.

## Status

Accepted.
