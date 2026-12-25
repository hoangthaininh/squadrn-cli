# 0074. doctor tries Claude Code's Linux sandbox

## Context

sync turns Claude Code's sandbox on in every account and workspace. On Linux `sqd doctor` checked only that
`bwrap` and `socat` are installed. On Ubuntu 26.04 both are, `bwrap` starts, and still each shell command of
Claude ends with `apply-seccomp: write /proc/self/setgroups … Permission denied`, while doctor said
`All checks passed`.

Claude Code starts `bwrap`, which makes a user namespace, and a helper in it makes another. Ubuntu keeps programs
from using such namespaces unless an AppArmor profile lets them. 24.04 has none for `bwrap`, which fails at
once. 26.04 has one, `bwrap-userns-restrict`, that allows `bwrap` and takes the capabilities from what it runs.

## Decision

- **doctor and init try it:** `bwrap` with namespaces of its own and no network, and in it `unshare --user`,
  which does what the helper does. Nothing is written. Without `unshare` only `bwrap` is tried.
- **A refusal is `dependency.sandbox_blocked`,** a failure in doctor like a missing `bwrap`, and a warning in
  init. A trial that could not run at all says nothing.
- **Under Ubuntu's restriction the hint is squadrn's own troubleshooting entry,** not Claude Code's page: its fix
  adds a profile named `bwrap`, the name 26.04's profile has, and which one counts depends on the order they
  load in. Any other refusal leads to Claude Code's page.
- squadrn only says what to run. It needs `sudo` and loosens a protection of the system, so it stays with the user.

## Consequences

- Checked on Ubuntu 24.04 and 26.04 machines, as they come, with the profile of Claude Code's docs, and with
  Ubuntu's own disabled as well: the trial agrees each time with `srt`, the sandbox runtime Claude Code uses.
- `sqd doctor` now exits 3 on machines where the sandbox never worked, some CI containers among them.
- The sandbox cannot be turned off from the profile. Someone who cannot fix the machine has only failing
  commands or commands outside the sandbox; a key for it is a decision of its own.

## Rejected

- **Reading the AppArmor settings.** Other systems refuse for other reasons, and the profiles that are loaded
  can be read only as root.
- **Not turning the sandbox on where it fails.** It would drop a protection without a word.

## Status

Accepted. Adds to ADR 0023.
