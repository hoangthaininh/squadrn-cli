# Troubleshooting

Every error has a code, as does each problem `sqd doctor` reports. This page has one entry
per code: what the message means, how to fix it, and the command that confirms the fix.

## Read an error

An error has up to three lines:

```text
error: profile has 1 problem
  Fix each problem listed above, then run the command again.
  The fix is an edit to squadrn.toml.
```

The first line says what went wrong, the second why it matters, and the third what to do,
often as a `Run:` line with a command you can copy and run as it is. When you mistyped a
name, the `Run:` line is your command with the nearest name in its place. `sqd doctor` prints
the same problems as `fail` or `warn` lines, one per check, each followed by its code and
its fix, and ends with the commands to run next, each once:

```text
workspace acme  (~/work/acme)
  fail  codex   acme-codex is not signed in
                auth.signed_out  Run: sqd account login acme-codex

1 failure, 0 warnings
Next: sqd account login acme-codex
```

With `--json`, the code is in the `code` field of each item of `errors` (see
[JSON output](#json-output)), so you can find its entry here by name.

## JSON output

Every command with `--json` prints one JSON object on stdout, in the same envelope:

```json
{
  "schema_version": 1,
  "command": "doctor",
  "ok": false,
  "data": { "checks": [] },
  "errors": [
    { "code": "auth.signed_out", "message": "acme-codex is not signed in", "hint": "sqd account login acme-codex", "note": "" }
  ]
}
```

- `schema_version` changes only when the envelope or a command's `data` changes in a way that
  breaks a script.
- `command` is the command path after `sqd`, such as `account show`.
- `ok` is `true` when `errors` is empty; the exit code says the same thing.
- `data` holds the result of the command, or `null`; its keys are on the command's page in
  [the reference](reference/sqd.md).
- `errors` is always an array. Each error has `code` (an entry of this page), `message` (the
  first line of the text error), `hint` (a command to run as it is, or empty) and `note` (an
  explanation when no command fixes it, or empty). An error that counts problems, such as
  `profile.invalid`, adds `problems`: an array of `{path, message}`.

## Exit codes

| Code | Meaning |
| --- | --- |
| 0 | Success |
| 1 | The command failed, or you answered no at a question (or closed its input with Ctrl+D) |
| 2 | Wrong flag or argument, or a confirmation was needed and no terminal was attached |
| 3 | A check found a problem (`sqd doctor`, `sqd secret check`, a sign-in check) |
| 4 | A program squadrn needs is missing |
| 5 | The workspace's policy blocked the agent |
| 127 | The agent you typed is not installed, and your profile does not use it |
| 130 | Interrupted with Ctrl+C, also at a question |

## Before anything else

1. Run `sqd doctor`. It checks the machine and every workspace and names the code of each
   problem.
2. Run `sqd which claude` (or `codex`) in the folder where something looks wrong. It shows
   the workspace, account, binary, arguments and environment the shim would use there.
3. To run an agent without squadrn for one command, set `SQUADRN_DISABLE=1`:
   `SQUADRN_DISABLE=1 claude`. The shim then starts the real binary unchanged.

If none of the entries below helps, see [Report a bug](#report-a-bug).

## Usage

### `usage.invalid`

```text
error: <what was wrong with the command line>
  Check the flags for this command.
  Run: sqd <command> --help
```

Exit code 2. A flag, argument or value is wrong: an unknown flag, a missing argument, a name
with characters squadrn does not accept, a value outside the allowed list, or two flags that
ask for different outputs, such as `sqd env --json --format fish`. When the mistake is close
to a real command, flag, account or workspace, the message suggests it and the `Run:` line is
your command with the suggestion in place:

```text
error: unknown account "personall-claude"
  Did you mean "personal-claude"?
  Run: sqd account show personal-claude
```

An account or workspace name with no near match points at `sqd account list` or
`sqd workspace list` instead.

**Fix:** run the suggested command, or read the help of the command and run it again with
valid arguments.

**Check:** `sqd <command> --help`

### `usage.confirmation_required`

```text
error: confirmation needed but no terminal is attached
  Changes to your files need an explicit yes.
  Run: sqd account purge old-claude --yes
```

Exit code 2. The command changes files and asks before doing so, but stdin or stderr is not a
terminal (a script, a pipe, CI), so it cannot ask. `--quiet` without `--yes` also ends here,
because a quiet command does not ask. The `Run:` line repeats your command with its
arguments and flags, plus `--yes`.

**Fix:** look at what the command would do with `--dry-run`, then run it again with `--yes`.

**Check:** `sqd <command> --dry-run`

## Machine and installation

### `dependency.missing`

```text
error: git is not installed
  squadrn needs git to read and update the profile.
  Run: xdg-open https://git-scm.com/downloads
```

Exit code 4. A program squadrn needs is not on `PATH`: `git`, or the real `claude` or
`codex` binary that the shim starts. The shim looks for the real binary on `PATH`, skipping
its own folder, so this error also appears when the only `claude` on `PATH` is the shim. An agent
your profile does not use gives [`agent.not_installed`](#agentnot_installed) instead. On macOS the
`Run:` line says `open`.

**Fix:** install the program from the link on the `Run:` line, then open a new shell so
`PATH` is read again.

**Check:** `sqd doctor`

### `dependency.sandbox_blocked`

```text
  fail  sandbox  this Linux does not let Claude Code's sandbox start
                 dependency.sandbox_blocked  Run: xdg-open https://github.com/hoangthaininh/squadrn-cli/blob/main/docs/troubleshooting.md#dependencysandbox_blocked
```

`sqd doctor` exits 3; `sqd init` warns. squadrn turns Claude Code's sandbox on, and this system refuses what
it needs. Claude's shell commands then fail, often with `apply-seccomp: … Permission denied`, or Claude asks to
run them outside the sandbox.

**Fix on Ubuntu,** where `sysctl kernel.apparmor_restrict_unprivileged_userns` prints `1`. These commands let
`/usr/bin/bwrap`, and what is started with it, use user namespaces again. That undoes a protection of Ubuntu for this
one program, so decide whether you want that on this machine.

1. Ubuntu 26.04 has a profile of its own for `bwrap`. If `/etc/apparmor.d/bwrap-userns-restrict` exists, disable it:

   ```sh
   sudo ln -s /etc/apparmor.d/bwrap-userns-restrict /etc/apparmor.d/disable/
   sudo apparmor_parser -R /etc/apparmor.d/bwrap-userns-restrict
   ```

2. Add the profile of [Claude Code's docs](https://code.claude.com/docs/en/sandbox-troubleshooting#add-an-apparmor-profile-for-bubblewrap):

   ```sh
   sudo tee /etc/apparmor.d/bwrap > /dev/null <<'EOF'
   abi <abi/4.0>,
   include <tunables/global>

   profile bwrap /usr/bin/bwrap flags=(unconfined) {
     userns,
     include if exists <local/bwrap>
   }
   EOF
   sudo systemctl reload apparmor
   ```

3. Start Claude Code again.

To undo it, delete `/etc/apparmor.d/bwrap` and the link in `/etc/apparmor.d/disable/`, then restart the machine.

**Fix elsewhere,** such as in a container: see [Claude Code's
docs](https://code.claude.com/docs/en/sandbox-troubleshooting#commands-run-unsandboxed).

**Or work without the sandbox:** `safety = "basic"` in `[workspace.<name>.agent]` keeps squadrn's other rules
([Safety levels](profile.md#safety-levels)). doctor stops asking once no workspace has the sandbox.

**Check:** `sqd doctor`

### `dependency.sandbox_missing`

```text
fail  sandbox bwrap and socat not installed, which Claude Code's sandbox needs
              dependency.sandbox_missing  Run: sudo apt-get install bubblewrap socat
```

Exit code 4 (from `sqd doctor`; `sqd init` prints the same as a warning). On Linux, Claude
Code's sandbox runs commands through `bwrap` (package `bubblewrap`) and `socat`. Without
them it does not start, and the commands Claude runs are not sandboxed. The `Run:` line uses
the package manager found on the machine: `apt-get`, `dnf`, `zypper`, `pacman` or `apk`.
With none of them, it opens the sandbox's prerequisites page.

**Fix:** run the command on the `Run:` line.

**Check:** `sqd doctor`

### `state.no_home`

```text
error: the HOME variable is not an absolute path
  squadrn keeps its files under your home directory and will not guess another place.
  Set HOME to your home directory, then run the command again.
```

Exit code 1. `HOME` is empty or relative, which happens in some service managers, `env -i`
and minimal containers.

**Fix:** set `HOME` to your home directory, for example `export HOME=/home/you`.

**Check:** `sqd version`

### `config.invalid`

```text
error: ~/.config/squadrn/config.toml is not a valid config file: <reason>
  squadrn reads the settings of this machine from it.
  Fix the file, then run the command again.
```

Exit code 1. `config.toml` holds the settings of this machine: `profile_dir`,
`trusted_commit`, `require_signed`, `usage_warn` (a whole number from 1 to 100) and
`[gate].default_timeout` (at most `180s`). The reason
names the key and the problem; any other key, such as a typo like `require_sign`, is
reported with its line, so a misspelled setting never leaves a check silently off. Earlier
versions accepted `[ui].color` and `[log].level` without reading them; the reason now says
they are no longer read: delete them, and use `--color` or `NO_COLOR` for color. Because
the shim reads this file too, `claude` and `codex` stop in every workspace until it is fixed;
the status line falls back to the default `usage_warn`.
The same code reports an account's `settings.json` that is not valid JSON during `sqd sync`.

**Fix:** edit the file named in the message; the reason says which key is wrong. To start an
agent meanwhile, use `SQUADRN_DISABLE=1 claude`.

**Check:** `sqd doctor`

### `install.name_conflict`

```text
warning: sqd on PATH is /usr/local/bin/sqd, another program
  Typing sqd runs that program instead of squadrn.
  Use the full name squadrn, which always works.
```

Exit code 3 (from `sqd doctor`). Another program named `sqd` comes first on `PATH`.

**Fix:** use `squadrn` instead of `sqd`; every command works with either name. Or put the
folder that holds squadrn (`~/.local/bin` for the install script) before the other program's
folder on `PATH`.

**Check:** `squadrn doctor`

### `shim.not_first`

```text
error: claude on PATH is /home/you/.local/bin/claude, not the squadrn shim
  Sessions started from this shell would use the agent's default account.
  Open a new shell after sqd init, or put ~/.local/share/squadrn/shims first on PATH in your shell's startup file.
```

Exit code 3 (from `sqd doctor`). Typing `claude` or `codex` runs the agent directly, so it
uses its default account in every folder. Usually the shell was opened before `sqd init`
added the `PATH` line, or a line added later (by an agent installer or a version manager)
puts its folder in front.

Inside a session the shim started, this check is not made: the shim takes its own folder off
`PATH` for the agent it runs, so a `sqd doctor` run from there (by the agent, or in a shell
the session opened) would always find another `claude`. `doctor` prints an info line instead,
`claude not checked: this session's PATH leaves out ...`; run `sqd doctor` in a new shell
to check `PATH`.

**Fix:** open a new shell. If the problem stays, make sure this line is the last `PATH`
change in `~/.zshrc`, or for bash in `~/.bashrc` and its login file:

```sh
export PATH="$HOME/.local/share/squadrn/shims:$PATH"
```

**Check:** `sqd doctor` shows `ok    shim`.

### `shim.login_shell`

```text
warning: ~/.profile does not put the shims first on PATH
  In tmux and over SSH bash reads it, and would run claude without squadrn.
  Run: sqd init
```

Exit code 3 (from `sqd doctor`), when your shell is bash. A terminal inside tmux, a session over SSH and, on macOS, each terminal is a
login shell. It reads the first of `~/.bash_profile`, `~/.bash_login` and `~/.profile` that exists, and there another folder with a
`claude`, such as `~/.local/bin`, can come first.

**Fix:** run `sqd init`. It offers to add the line to that file, and changes nothing else that is set up.

**Check:** `sqd doctor`, and `command -v claude` in a new tmux window.

### `shim.missing`

```text
error: no claude on PATH, so sessions cannot start through the squadrn shim
  The shim folder is not on PATH in this shell, or sqd sync has not made the shims yet.
  Open a new shell after sqd init and run sqd sync, or put ~/.local/share/squadrn/shims first on PATH.
```

Exit code 3 (from `sqd doctor`). Neither the shim nor the agent itself is on `PATH`: the
shell was opened before `sqd init` added the `PATH` line, or `sqd sync` has not created the
shim links. `sqd doctor` also reports the agent as not installed when it is missing.

**Fix:** open a new shell and run `sqd sync`. If the problem stays, add the `PATH` line from
[`shim.not_first`](#shimnot_first) yourself.

**Check:** `sqd doctor` shows `ok    shim`.

### `env.credential_override`

```text
warning: ANTHROPIC_API_KEY is set in this shell
  The shim unsets it, but an agent started without the shim would use it instead.
  Run: unset ANTHROPIC_API_KEY
```

Exit code 3 (from `sqd doctor`). A variable that picks the agent's sign-in, such as
`ANTHROPIC_API_KEY`, `CLAUDE_CODE_OAUTH_TOKEN` or `CODEX_API_KEY`, is set in your shell. The
shim removes these for every account, so sessions started through it are not affected; an
agent started any other way (an IDE, a script with a full path) would use that key instead
of the account's sign-in.

**Fix:** remove the variable from your shell's startup files, then `unset` it in the open
shell. If Claude Code reaches Anthropic through a gateway of your company (`ANTHROPIC_BASE_URL`,
`ANTHROPIC_CUSTOM_HEADERS`), put the variable in the `env` of the account's own `settings.json`,
`~/.local/share/squadrn/accounts/claude/<account>/settings.json`, which sync leaves alone (ADR 0087).

**Check:** `sqd doctor`

### `auth.shared_profile`

```text
warning: an Anthropic profile is active in ~/.config/anthropic
  Every account outside squadrn shares it, and it ranks above a claude.ai sign-in.
  Deactivate the profile with the tool that created it.
```

Exit code 3 (from `sqd doctor`). A profile written by another Anthropic tool is active in
the shared Anthropic configuration folder. squadrn gives each account its own
`ANTHROPIC_CONFIG_DIR`, so its sessions do not see it, but sessions started outside squadrn
would sign in with it.

**Fix:** deactivate or remove the profile with the tool that created it.

**Check:** `sqd doctor`

### `agent.not_installed`

```text
error: codex is not installed
  Nothing in your profile uses it; squadrn's codex command is there for when you install it.
  Run: xdg-open https://learn.chatgpt.com/docs/codex/cli
```

Exit code 127, as a shell gives for a command that is not there. squadrn puts a `claude` and a
`codex` command on `PATH` whether or not the agent is installed, so that one you install later
runs with the right account at once. This one is not installed, and your profile has no account
for it. `SQUADRN_DISABLE=1` gives the same for any agent that is not installed, and the second line then says so.

**Fix:** nothing, if you do not want this agent. Otherwise install it from the link on the `Run:`
line, then add an account for it: `sqd account add codex <name>`.

**Check:** `sqd agent list --all`

### `agent.version_untested`

```text
error: claude 2.2.0 is 2.2.0 or newer, past the tested range 2.1.293 to 2.1.337
  Behavior squadrn relies on may have changed in this version; update squadrn, or read its release notes before forcing.
  Run: sqd sync --force
```

Exit code 1 from `sqd sync`; a warning (exit code 3) from `sqd doctor`. Each squadrn release
is tested with a range of agent versions and accepts newer releases up to a ceiling, both of
which `sqd version` prints. Claude Code and Codex update often, so a release newer than the
newest tested one is common: below the ceiling (the next minor release of Claude Code, five
minor releases ahead for Codex) `sync` goes on and `doctor` shows an `info` line. At the
ceiling and past it, squadrn stops because a change in the agent could change what its
settings mean.

**Fix:** update squadrn first; a newer release may cover the version. If you already run the
newest squadrn, read its release notes, then run `sqd sync --force`. `--force` only skips
this check.

**Check:** `sqd version` shows the tested range and the ceiling; `sqd doctor` shows the
version in use.

### `agent.version_unsupported`

```text
error: claude 2.1.200 is older than 2.1.293, the oldest version squadrn supports
  Features squadrn relies on may be missing from this version.
  Run: claude update
```

Exit code 1 from `sqd sync`; a warning (exit code 3) from `sqd doctor`. The settings squadrn
writes use features the oldest tested release already has; an older agent may ignore them or
reject them.

**Fix:** update the agent. Claude Code updates with `claude update`, Codex with `codex update`
or the install command in the [Codex CLI docs](https://learn.chatgpt.com/docs/codex/cli)
("Update Codex"); an agent installed with npm or Homebrew updates through that tool. If you
must keep the old version, `sqd sync --force` skips the check.

**Check:** `sqd doctor` shows the version in use.

### `agent.version_unreadable`

```text
error: could not read the claude version
  squadrn cannot check it against the tested range; sqd sync --force skips the check.
  Run: claude --version
```

Exit code 1 from `sqd sync`; a warning (exit code 3) from `sqd doctor`. `claude --version` or
`codex --version` exited with an error or printed no `major.minor.patch` version on its first
line, so squadrn cannot tell whether it supports the agent. A wrapper script in place of the
agent, or a broken install, are the usual causes.

**Fix:** run the command the hint shows. If it fails, reinstall the agent. If it prints a
version in another form and the agent works, run `sqd sync --force`.

**Check:** `sqd doctor`

### `agent.exec_failed`

```text
error: could not run claude: exec format error
  squadrn ran it only to read its version or sign-in, so nothing was changed.
  Run: claude --version
```

Exit code 1. squadrn started the agent only to read something from it, such as its version
during `sqd sync` (also with `--dry-run`) or how an account is signed in after
`sqd account login`, and the system could not run the program at all. `exec format error`
means the file is not a program for this machine: a binary for another CPU, a download cut
short, or a script without a `#!` line. `permission denied` means it is not executable.

**Fix:** run the command on the `Run:` line, which shows the same error without squadrn;
reinstall the agent if it fails.

**Check:** `claude --version` (or `codex --version`) prints a version, then run the squadrn
command again.

### `agent.version_too_old`

```text
warning: claude 2.1.300 is older than 2.1.323, which Code Mode needs
  Workspace acme turns that feature on.
  Run: claude update
```

Exit code 3 (from `sqd doctor`). A workspace turns on a feature (such as `code_mode`) that
this version of the agent does not have yet.

**Fix:** update the agent with the command on the `Run:` line, or turn the feature off in
the workspace's `[workspace.<name>.agent]` table.

**Check:** `sqd doctor`

### `agent.timeout`

```text
warning: claude auth status gave no answer within 2 seconds
  The doctor stops waiting so that it never hangs, and skips this check.
  Run the command yourself to see what it waits for.
```

Exit code 3 (from `sqd doctor`). A command the doctor runs did not answer in time. Common
causes: no network, a sign-in prompt, a cold start right after a reboot (on macOS the first
`git` call can take seconds).

**Fix:** run the command from the message yourself in the same folder and see what it waits
for.

**Check:** `sqd doctor`

### `internal.unexpected`

```text
error: unexpected error: <summary>
  This is a bug in squadrn; attach the output of this command to a GitHub issue.
  Run: sqd doctor --json
```

Exit code 1. Something happened that squadrn does not expect, for example the shim calling
itself more than three times in a row. It is a bug.

**Fix:** open an issue as described in [Report a bug](#report-a-bug). To keep working
meanwhile, start the agent with `SQUADRN_DISABLE=1`.

**Check:** run the command that failed again.

## Profile

### `profile.not_found`

```text
error: no profile found at ~/.config/squadrn/profile/squadrn.toml
  squadrn needs a profile that maps workspaces to accounts.
  Run: sqd init --template
```

Exit code 1. There is no `squadrn.toml` at the path in `config.toml` (`profile_dir`). The
shim stops too, inside and outside workspaces.

**Fix:** run `sqd init --template` for a new profile, or `sqd init --profile <git-url>` to
clone a shared one. If the profile lives elsewhere, set `profile_dir` in
`~/.config/squadrn/config.toml`.

**Check:** `sqd profile path`

### `profile.invalid`

```text
  account.acme-claude.plan: plan "max" needs a [tier.claude.max] table
error: profile has 1 problem
  Fix each problem listed above, then run the command again.
  The fix is an edit to squadrn.toml.
```

Exit code 1. The profile breaks one or more rules. Each problem is printed on its own line
before the error, as the key path and a sentence, sorted by path; `sqd doctor` lists them
under its `profile` line, and `--json` puts them in the error's `problems` array. A TOML syntax error is
reported alone, with its line and column. A profile repository that holds anything but
`squadrn.toml`, `policies/*.md`, `AGENTS.md` and `README.md`, or holds an executable file or
a link, is invalid too. The shim stops on an invalid profile, so a typo blocks `claude` until
it is fixed.

**Fix:** edit the keys listed; [the profile reference](profile.md) lists every key and rule.
To start an agent meanwhile, use `SQUADRN_DISABLE=1 claude`.

**Check:** `sqd workspace list` reads and checks the whole profile.

### `profile.dirty`

```text
error: profile has uncommitted changes
  Pulling now could mix your edits with incoming ones.
  Run: git -C ~/.config/squadrn/profile status
```

Exit code 1 (from `sqd profile pull`). The profile repository has changes that are not
committed.

**Fix:** commit or discard them with `git -C ~/.config/squadrn/profile`, then pull again.

**Check:** `sqd profile status` shows `state    clean`.

### `profile.history_rewritten`

```text
error: profile history was rewritten upstream
  This can mean the repository was tampered with; nothing was changed.
  Check with the profile's owner before trusting it again.
```

Exit code 1 (from `sqd profile pull`). The remote's branch no longer contains the commit this
machine trusts (`trusted_commit`), so a fast-forward is impossible. That happens after a force
push, which can be legitimate or a sign of tampering. When the remote still contains the
trusted commit and only your local commits differ, the error is `profile.diverged` instead.

**Fix:** ask the profile's owner why the history changed. Once you trust the new history,
reset the clone to it with git and run `sqd profile pull`: it shows every commit since your last
approval and what they let agents do, and asks.

**Check:** `sqd profile status`

### `profile.unsigned`

```text
error: profile commit 3f2a9c1 has no valid signature
  Your config.toml sets require_signed, so every new profile commit needs one; nothing changed.
  Run: git -C ~/.config/squadrn/profile verify-commit 3f2a9c1
```

Exit code 1 (from `sqd profile pull`). `require_signed = true` in `config.toml`, and a new
commit has no signature git can verify.

**Fix:** ask the author to sign the commit, or import the signer's key so git can verify it.
To stop requiring signatures, set `require_signed = false`.

**Check:** the `Run:` line; then `sqd profile pull`. `sqd init --profile <url>` checks the commit it
pins the same way, and keeps the clone so you can look at it.

### `profile.diverged`

```text
error: profile has local commits and new commits on origin
  Both follow the commit you trusted, so this is not a rewrite, but they cannot be fast-forwarded; nothing was changed. Rebase, then run sqd profile pull to review the result.
  Run: git -C ~/.config/squadrn/profile pull --rebase
```

Exit code 1 (from `sqd profile pull`). The profile folder has commits the remote does not, and
the remote has commits the folder does not, but both start from `trusted_commit`. This is the
usual result of `sqd account add` or `sqd workspace add` committed on two machines.

**Fix:** run `git -C ~/.config/squadrn/profile pull --rebase` and resolve any conflict in
`squadrn.toml`, then `sqd profile pull`: it shows every commit since the trusted one, yours and
the remote's, and pins the result once you approve. Push your commits afterwards.

**Check:** `sqd profile status` shows no untrusted commits.

### `profile.no_remote`

```text
error: profile at ~/.config/squadrn/profile has no Git remote
  squadrn shares and pulls the profile through its remote, and never replaces a profile that exists.
  Run: git -C ~/.config/squadrn/profile remote add origin <git-url> && git -C ~/.config/squadrn/profile push -u origin HEAD
```

Exit code 1. `sqd profile pull` found no remote to pull from and no commit of this machine left
to approve, or `sqd init --profile <url>` found
a profile already here with no remote: a profile made with `sqd init --template`. `init` does
not clone over it.

**Fix:** to share this profile through the URL, create an empty repository there and run the
`Run:` line; with `init --profile`, the line holds the URL you gave. To use the repository's
profile instead of this one, move the folder away
(`mv ~/.config/squadrn/profile ~/.config/squadrn/profile.old`) and run
`sqd init --profile <url>` again.

**Check:** `sqd profile status` shows the remote.

### `profile.no_toml`

```text
error: https://github.com/acme/notes.git holds no squadrn.toml
  A profile repository has squadrn.toml at its root; the clone was removed.
  Check the URL, or add squadrn.toml to that repository.
```

Exit code 1 (from `sqd init --profile <url>`). The repository has commits but no `squadrn.toml` at its
root, so it is not a profile. `init` removed the clone, so it can run again. An empty
repository is not an error: `init` commits the template in it for you to push.

**Fix:** check the URL. To turn the repository into a profile, add `squadrn.toml` to it (start
from `sqd init --template` on another machine, or the example in
[the profile reference](profile.md)), then run `init` again.

**Check:** `git ls-remote <url>` lists the branch, and its tree holds `squadrn.toml`.

### `profile.no_upstream`

```text
error: profile branch main tracks no branch of origin
  New profile commits come from the branch it tracks, and it tracks none yet.
  Run: git -C ~/.config/squadrn/profile push -u origin HEAD
```

Exit code 1 (from `sqd profile pull`). The profile has a remote but its branch does not track a
branch there, as after `git remote add` without a push.

**Fix:** push the branch with `-u` as the `Run:` line shows. If the remote already has the
profile on that branch, track it instead:
`git -C ~/.config/squadrn/profile branch --set-upstream-to=origin/main`.

**Check:** `sqd profile status` shows the remote and the branch; `sqd profile pull` runs.

### `profile.other_remote`

```text
error: profile at ~/.config/squadrn/profile already comes from https://github.com/acme/profile.git
  An existing profile is never replaced, so https://github.com/globex/profile.git was not cloned.
  Run: mv ~/.config/squadrn/profile ~/.config/squadrn/profile.old && sqd init --profile https://github.com/globex/profile.git
```

Exit code 1 (from `sqd init --profile <url>`). A profile is already here, cloned from another
URL. `init` keeps it rather than replacing the accounts and workspaces this machine uses.

**Fix:** to switch profiles, run the `Run:` line: it moves the current profile aside and clones
the new one, which `init` then pins. A URL with a token is shown with `***`; type the token back
in. If the two URLs name the same repository (SSH and HTTPS), nothing needs fixing: run `sqd
init` without `--profile`.

**Check:** `sqd profile status` shows the remote.

### `profile.not_approved`

```text
error: checked-out commit 9b1d2e4 is not the one you approved (3f2a9c1)
  Agents keep the profile you approved last, and sync stops until you review these commits; profile pull shows them and asks to approve them.
  Run: sqd profile pull
```

Exit code 3 (from `sqd sync`, `sqd account token`, `account add --commit` and `workspace add --commit`;
`sqd doctor` reports it as a warning). The profile folder's HEAD is neither the `trusted_commit` in
`config.toml` nor a commit before it: someone committed in the folder, or a plain `git pull`
moved it, without `sqd profile pull`. Agents and hooks are not affected: they keep running on
the snapshot the last sync approved.

**Fix:** run `sqd profile pull`. With nothing new upstream it shows the commits since the
trusted commit with their diff and, once you approve, pins HEAD. This works without a remote
too, for a profile started with `sqd init --template` and never pushed. Then run `sqd sync`.
If you did not make those commits, reset the folder to the trusted commit instead
(`git -C ~/.config/squadrn/profile reset --hard <trusted_commit>`).

**Check:** `sqd profile status` shows no untrusted commits; `sqd sync` runs.

### `profile.uncommitted`

```text
error: profile has changes that are not committed
  Only committed changes you approve reach agents; after this commit, sqd profile pull approves it.
  Run: git -C ~/.config/squadrn/profile commit -a -m 'Update the profile'
```

Exit code 1 (from `sqd sync` and the `--commit` flag; `sqd doctor` reports it as a warning).
`squadrn.toml`, `AGENTS.md` or a file in `policies/` has changes that are not committed, for
example after `account add` without `--commit` or an edit by hand. sync stops on them only
for a profile shared through a remote, which applies only committed content you approved; a
profile kept only on this machine needs no commit. `--commit` stops on them in both cases,
since it would approve those changes without showing them.

**Fix:** review the change with `git -C ~/.config/squadrn/profile diff`, commit it, run
`sqd profile pull` to approve the commit, then `sqd sync`. To drop the change instead:
`git -C ~/.config/squadrn/profile checkout -- squadrn.toml`. Next time, `sqd account add` and
`sqd workspace add` with `--commit` commit and approve in one step.

**Check:** `sqd profile status` shows `clean`.

### `profile.no_snapshot`

```text
error: no approved profile on this machine yet
  Agents and hooks run only on a profile you approved, and sync records it.
  Run: sqd sync
```

Exit code 1. The shim, the launcher, the hooks and the commands that read the profile in use
found no approved snapshot for this profile folder. It happens once after upgrading from
v0.1.0-rc.1, which had no snapshot, and after pointing `profile_dir` or `SQUADRN_PROFILE_DIR`
at another folder: each folder has its own snapshot.

**Fix:** run `sqd sync`. With a trusted commit it writes the snapshot from that commit
without asking again; a profile that is not a Git repository is shown in full and approved
once.

**Check:** `sqd which claude` in a workspace folder names the account.

### `profile.not_synced`

```text
warning: the profile in use is not the one you approved
  Agents and hooks read the copy the last sync approved; profile changes since then wait for sync.
  Run: sqd sync
```

Exit code 3 (from `sqd doctor`). The snapshot agents run on comes from another commit than
the profile's approved HEAD, as right after `sqd profile pull`; or, for a profile that is not
a Git repository, `squadrn.toml` changed since the last sync.

**Fix:** run `sqd sync` (`--dry-run` first to see the plan). For a profile without Git, sync
shows the changed lines and asks before it uses them.

**Check:** `sqd doctor` has no profile warning.

### `profile.not_a_repo`

```text
error: profile at ~/.config/squadrn/profile is not a Git repository
  The --commit flag records the change as a commit of the profile and approves it; make it a repository, then run the command again.
  Run: git -C ~/.config/squadrn/profile init
```

Exit code 1, from `sqd account add --commit` and `sqd workspace add --commit`. Nothing was
appended.

**Fix:** run the command without `--commit`; `sqd sync` then shows the change and asks. Or
make the folder a Git repository as the hint says, commit `squadrn.toml`, and run the command
again with `--commit`.

**Check:** `git -C ~/.config/squadrn/profile status` works.

## Workspaces

### `workspace.not_found`

```text
error: no workspace contains ~/scratch
  Each workspace owns one folder tree; this folder is outside all of them.
  Run: sqd workspace list
```

Exit code 1 (from `sqd run` and `sqd env`). The current folder is not inside any workspace.
Outside workspaces the shim starts the agent with its default account; `sqd run` and
`sqd env` need a workspace.

**Fix:** `cd` into a workspace folder, pass `--workspace <name>` where the command accepts
it, or add one with `sqd workspace add <name>` from that folder.

**Check:** `sqd which claude`

### `workspace.exists`

```text
error: workspace "acme" already exists
  Workspace names must be unique in the profile.
  Run: sqd workspace list
```

Exit code 1 (from `sqd workspace add`), like `account.exists`.

**Fix:** pick another name, or edit the existing `[workspace.<name>]` table in
`squadrn.toml`.

**Check:** `sqd workspace list`

### `workspace.agent_not_allowed`

```text
error: codex is not configured for workspace "acme"
  Each workspace lists the agents it may use. To run it anyway with your default account, set SQUADRN_DISABLE=1.
  Run: sqd workspace show acme
```

Exit code 5. The workspace has no `codex` (or `claude`) key, so that agent may not run
there. This is a policy, not a fault: a client may allow only one agent.

**Fix:** if the agent should be allowed, add the key to the workspace in `squadrn.toml`
(`codex = "<account>"`) and run `sqd sync`. To run it once with your default account, use
`SQUADRN_DISABLE=1 codex`.

**Check:** `sqd workspace show <name>`

### `workspace.not_synced`

```text
error: workspace "acme" is not set up on this machine
  ~/.local/share/squadrn/workspaces/acme/settings.json is missing; sqd sync writes it from the profile.
  Run: sqd sync
```

Exit code 1. The profile has the workspace, but this machine does not have its files yet:
the account folder or the workspace settings file. This is normal right after
`sqd workspace add`, `sqd account add` or a `sqd profile pull`. `sqd doctor` reports it
once per workspace, however many of its files are missing: a failure when a session could
not start, a warning when only a link such as the account's `ide` folder is missing.

**Fix:** run `sqd sync`.

**Check:** `sqd which claude` in the workspace folder.

### `workspace.dir_missing`

```text
warning: folder ~/work/acme of workspace "acme" does not exist on this machine
  Agents use the workspace only inside that folder; clone or create it here.
  Run: mkdir -p ~/work/acme
```

Exit code 3 (from `sqd doctor`). The profile is shared between machines, and this one does
not have the workspace's `dir` yet, so the workspace has no effect here.

**Fix:** clone the projects of the workspace into that folder, or create it with the command
on the `Run:` line. If the folder lives elsewhere on this machine, the workspace's `dir` in
`squadrn.toml` is wrong for it: workspaces use one path on every machine, so move the folder.

**Check:** `sqd doctor`

### `workspace.gate_missing`

```text
warning: gate command pnpm of workspace "acme" is not on PATH
  Claude skips the gate that checks its work before it stops while the program is missing.
  Install pnpm, or change gate.command of the workspace in squadrn.toml.
```

Exit code 3 (from `sqd doctor`). The first word of `gate.command` in the workspace's
`[workspace.<name>.gate]` table is not a program on the `PATH` of this shell, so the gate
cannot run: Claude finishes, and a line in the session says that the work is not checked. A command that starts with a shell builtin, a
variable or a relative path is not checked.

**Fix:** install the program, or change `gate.command` in `squadrn.toml` to one this machine
has.

**Check:** `sqd doctor`

### `workspace.gate_no_sandbox`

```text
warning: the gate of workspace "acme" cannot run without bwrap
  On Linux the gate runs in a sandbox, since Claude can write what it runs. Without one it does not run, and Claude's work is not checked.
  Install bubblewrap, or set sandbox = false in the workspace's gate table in squadrn.toml.
```

Exit code 3 (from `sqd doctor`). The workspace has a [gate](profile.md#workspacenamegate), and its sandbox needs `bwrap`, which is not on
the `PATH`. A session says so too when Claude stops: `has no sandbox to run in`. That line can also come from a system that does not
let `bwrap` start; see [`dependency.sandbox_blocked`](#dependencysandbox_blocked).

**Fix:** install the package `bubblewrap`, or set `sandbox = false` for a check you let run with your full access.

**Check:** `sqd doctor`

### `workspace.advisor_deprecated`

```text
warning: workspace "acme" sets an advisor, which Claude Code turns off from January 5, 2027
  Sessions then run without it; the Claude Code docs recommend one strong model for the session instead.
  Remove advisor from [workspace.acme.agent] in squadrn.toml, then run sqd sync.
```

Exit code 3 (from `sqd doctor`); `sqd sync` prints it and goes on. Claude Code
[deprecated the advisor](https://code.claude.com/docs/en/advisor). It turns off on January 5,
2027 UTC for Claude subscriptions and Console accounts, and on January 20 for Enterprise
organizations billed through AWS Marketplace, Claude Platform on AWS and Claude Models on Google
Cloud (Anthropic managed).

**Fix:** remove `advisor` from the workspace's `agent` table, set `model` there if you want a
stronger main model, and run `sqd sync`. To keep the advisor, export
`CLAUDE_CODE_ENABLE_DEPRECATED_ADVISOR=1` in your shell's startup file (Claude Code v2.1.353 or
later); squadrn then stops warning.

**Check:** `sqd doctor`

### `workspace.selection_stale`

```text
warning: account acme-claude-2 picked for claude in workspace "acme" is no longer in its pool
  Sessions there use the default account acme-claude until you pick another one.
  Run: cd ~/work/acme && sqd use --reset --agent claude
```

Exit code 3 (from `sqd doctor`). `sqd use` recorded an account for this workspace on this
machine, and the approved profile no longer lists it in the workspace's `claude` or `codex`
pool. The pick takes no effect: the shim, `sqd run` and the launcher use the pool's default
instead (ADR 0039).

**Fix:** forget the pick with `sqd use --reset` in the workspace's folder, as on the `Run:`
line, or pick another account of the pool with `sqd use <account>`.

**Check:** `sqd use` in the workspace's folder.

### `workspace.no_spare_account`

```text
error: no other Claude account of workspace "acme" can take over
  Each other account of its pool is at its limit or refused, or the pool has no other one; sqd use shows which.
  Run: sqd use
```

Exit code 1, from `sqd use --next`. Nothing changed: the workspace keeps the account it had.

**Fix:** wait for the first reset `sqd use` lists, name an account anyway (`sqd use <account>`), or
add one to the `claude` list of the workspace in `squadrn.toml`.

**Check:** `sqd use`

### `session.no_transcript`

```text
error: no earlier claude session of ~/work/acme found for account acme-claude
  The account is switched; claude --resume lists the sessions you can resume on it.
  Run: claude --resume
```

Exit code 1. `sqd use <account> --continue` switched the account, then found no transcript of
the current folder in the folder of the account used before:
`projects/<project>/<session-id>.jsonl`, where `<project>` is the folder's path with every
character other than a letter or digit replaced by `-`. A path whose name would pass 200
characters is cut and hashed by Claude Code in a way its docs do not specify, so squadrn cannot
find it and ends here too. The new account stays in use.

**Fix:** start a new session, or pick one with `claude --resume`. To carry work over from
the old account, run `/squadrn-core:handoff` in the old session first; it writes
`HANDOFF.md` for the next one.

**Check:** `sqd use` shows the account in use.

### `session.name_open`

```text
error: a session named "payments-api" is open already
  It runs on acme-claude in ~/work/acme; other sessions find a session by its name.
  Run: sqd ps
```

Exit code 1. `sqd start` opens one session for each name in a workspace, so that "ask payments-api" means one of them.
A session that closed without saying so, as after `kill -9`, does not count once its inbox is gone.

**Fix:** go on in the terminal that has the session, close it, or take another name.

**Check:** `sqd ps`

### `session.resume_unsupported`

```text
error: --continue is not supported for codex yet
  Codex resumes a session by its id or name from its own folder, not from the folder of another account.
  Switch without --continue and start a new session; the old one stays with its account.
```

Exit code 1. The Codex docs describe `codex resume` with a session id, a name or `--last`,
read from the account's own folder; they give no way to resume a session of another
`CODEX_HOME` by path. Nothing was changed.

**Fix:** run `sqd use <account>` without `--continue`, then start a new Codex session.

**Check:** `sqd use`

### `launch.wrong_workspace`

```text
error: ~/code/globex belongs to workspace "globex", this session runs for "acme"
  A session keeps the account and settings of the workspace it started in.
  Run: cd ~/code/globex && claude
```

Exit code 1. A Claude Code session that belongs to one workspace tried to work in a folder of
another, for example a session dispatched to another repository from the agent view. The
launcher refuses to start the process, or the `guard-workspace` hook blocks the session's
prompts. The session's account must be the workspace's own Claude account even when
`SQUADRN_WORKSPACE` names the right workspace, so `sqd run claude --account <other>` in a
workspace folder whose Claude account is not `<other>` ends here too (ADR 0036). Any
account of the workspace's Claude pool may work there, not only the one `sqd use` picked, so
a session started before a switch keeps working (ADR 0039).

**Fix:** start a new session from the other workspace's folder, as on the `Run:` line, or
run `--account` sessions outside the workspace's folders.

**Check:** `sqd which claude` in that folder.

### `launch.no_settings`

```text
error: ~/code/acme/api is in workspace "acme", but this session has none of its settings
  It started in claude agents outside the workspace, for personal.
  Run: cd ~/code/acme/api && claude agents
```

Exit code 1, shown by Claude Code as the reason a prompt was blocked. The account is your own
`~/.claude` (`sqd account adopt`), so what a workspace adds, its rules and its model, comes from squadrn
as `claude` starts. `claude agents` opened outside the workspace started this session in one of its
repositories, and nothing gave it those settings (ADR 0079).

**Fix:** open `claude agents` in the workspace's folder, as on the `Run:` line, and start it there.

**Check:** `sqd which claude` in that folder.

### `launch.settings_identity`

```text
error: --settings may not set apiKeyHelper in workspace "acme"
  The workspace's account decides who a session runs as, not its settings.
  Take apiKeyHelper out of the settings, or change the account with sqd use.
```

Exit code 2. The settings you gave `claude` with `--settings` name who the session signs in as, or where it sends its requests:
`apiKeyHelper`, or an `env` with a variable such as `ANTHROPIC_API_KEY`. squadrn adds your settings to the workspace's, and the
account is the workspace's (ADR 0087).

**Fix:** take the key out of your settings. To work on another account, use `sqd use <account>`, or start the one session with
`sqd run claude --account <account>`. A gateway belongs in the `env` of the account's own `settings.json`.

### `launch.settings_unreadable`

```text
error: --settings ./mine.json cannot be used: not one JSON object
  Claude Code would start without it, and without the rules of the workspace.
  Give a file with one JSON object, or the JSON itself.
```

Exit code 2. squadrn could not read what you gave `claude` with `--settings`: the file is not there, not a regular file, larger
than 2 MiB, or not one JSON object. Comments and a comma after the last value are not JSON.

**Fix:** correct the path or the file. `python3 -m json.tool <file>` shows where it goes wrong.

### `launch.wrapper_invalid`

```text
warning: the launcher of acme-claude cannot be used: <reason>
  Background sessions would start without the check that keeps their workspace.
  Run: sqd sync
```

Exit code 3 (from `sqd doctor`). The account's `settings.json` has no `processWrapper`, it
points at another program, or a trial run of `squadrn internal launch` failed. A
`processWrapper` you set yourself turns the launcher off for that account; `sqd sync` warns
and keeps yours.

**Fix:** run `sqd sync`. If you set `processWrapper` yourself, remove it to let squadrn
manage it.

**Check:** `sqd doctor`

### `instructions.not_excluded`

```text
warning: ~/.claude/CLAUDE.md is not in claudeMdExcludes of account acme-claude
  Claude Code may load it in every workspace under your home folder.
  Run: sqd sync
```

Exit code 3 (from `sqd doctor`). Your personal instructions in `~/.claude` would be loaded
into sessions of this account, including client workspaces.

**Fix:** run `sqd sync`, which adds them to `claudeMdExcludes` in the account's
`settings.json`.

**Check:** `sqd doctor`

### `plugin.not_loaded`

```text
warning: squadrn-core is not loaded for acme-claude
  Its hooks would not guard commands or workspaces; managed settings may block plugin folders.
  Run: sqd sync
```

Exit code 3 (from `sqd doctor`). `claude plugin list --json`, run with the account, does not
show `squadrn-core@inline` as enabled. The plugin folder may be missing, or managed settings
from your organization may block plugins loaded from folders.

**Fix:** run `sqd sync`. If the warning stays, check whether your organization's managed
settings restrict plugins.

**Check:** `sqd doctor`

### `hook.binary_invalid`

```text
warning: the hooks of squadrn-core run /old/path/squadrn, which is not this squadrn
  Each hook would fail or run another version of squadrn.
  Run: sqd sync
```

Exit code 3 (from `sqd doctor`). The plugin's `hooks.json` points at a squadrn binary that
moved or was replaced, for example after switching from the install script to Homebrew.

**Fix:** run `sqd sync`.

**Check:** `sqd doctor`

## Accounts and sign-in

### `account.exists`

```text
error: account "acme-claude" already exists
  Account names must be unique in the profile.
  Run: sqd account list
```

Exit code 1 (from `sqd account add`).

**Fix:** pick another name, or use the existing account.

**Check:** `sqd account list`

### `account.not_synced`

```text
error: account "acme-claude" is in the profile, but not in use on this machine yet
  Commands use the copy of the profile the last sync approved, and this account came after it.
  Run: sqd sync
```

Exit code 1. `sqd account add`, or an edit, put the account in `squadrn.toml`, and `sqd sync` has not
applied it. Until then no command signs it in or shows it.

**Fix:** run `sqd sync`.

**Check:** `sqd account list`

### `account.adopted`

```text
error: account "personal" is your own ~/.claude on this machine
  Undo that first; the folder and its sign-in stay as they are.
  Run: sqd account adopt personal --undo
```

Exit code 1. `sqd account purge`, `sqd account remove` and `sqd account token` work on a folder squadrn made for the
account. This one uses yours, which squadrn never deletes or changes (ADR 0079).

**Fix:** run `sqd account adopt personal --undo`, then the command again.

**Check:** `sqd account list`

### `account.cannot_adopt`

```text
error: personal cannot be your own ~/.claude: no claude.ai sign-in is there
  That takes a Claude Code signed in to claude.ai, and one account at most.
  Run: SQUADRN_DISABLE=1 claude auth login
```

Exit code 1. `sqd account adopt` checks, without changing anything, that the account is a Claude account with
`auth = "subscription"`, that no other account is your `~/.claude`, that the shell does not set `CLAUDE_CONFIG_DIR`,
and that `claude auth status` reports a claude.ai sign-in there, with the email of `identity` when the profile has one.
The first line says which of these failed. On macOS it always stops: nobody has tried it with the Keychain yet.

**Fix:** run the command on the `Run:` line, then `sqd account adopt` again.

**Check:** `SQUADRN_DISABLE=1 claude auth status`

### `account.adoption_stale`

```text
warning: config.toml gives ~/.claude to personal, which is no Claude subscription account here
  No account uses that folder until one does.
  Run: sqd account adopt personal --undo
```

Exit code 3 (from `sqd doctor`, and `sqd account add` with that name). `sqd account adopt` noted the account in
`config.toml`, and since then the profile lost it, or changed how it signs in. squadrn ignores the note, and the next
`sqd sync` takes it out: otherwise a later account of that name would use your `~/.claude` without asking.

**Fix:** run `sqd sync`, or `sqd account adopt personal --undo`. To keep it, put the account back in the profile first.

**Check:** `sqd doctor`

### `account.in_use`

```text
error: account "acme-claude" is still used by workspace acme, acme-web
  A workspace cannot name an account the profile does not have.
  Take it out of the workspace in squadrn.toml, or run sqd workspace remove, then try again.
```

Exit code 1, from `sqd account remove`. Nothing changed.

**Fix:** give each workspace named another account, or remove it with `sqd workspace remove <name>`.

**Check:** `sqd workspace list`

### `account.removal_pending`

```text
error: account "acme-claude" is out of the profile, but still in use on this machine
  Sessions use the copy of the profile the last sync approved, and this account left after it.
  Run: sqd sync
```

Exit code 1, from `sqd account purge`. The account is no longer in `squadrn.toml`, and `sqd sync` has not
applied that yet.

**Fix:** run `sqd sync`, then purge.

**Check:** `sqd account list`

### `profile.not_removable`

```text
error: squadrn cannot take workspace.acme out of ~/.config/squadrn/profile/squadrn.toml
  It is not written as a [workspace.acme] table of its own, and squadrn edits only that form.
  Delete it from the file yourself, then run sqd sync.
```

Exit code 1, from `sqd account remove` and `sqd workspace remove`. The entry is written another way, such
as `acme = {dir = "…"}` under `[workspace]`. The file is as it was.

**Fix:** open the file `sqd profile path` names, delete the entry, then run `sqd sync`.

**Check:** `sqd sync --dry-run`

### `profile.not_editable`

```text
error: squadrn cannot change account.acme-2 in ~/.config/squadrn/profile/squadrn.toml
  It is not written as a [account.acme-2] table with its keys below, and squadrn edits only that form.
  Set auth, secret and secret_expires there yourself, then run sqd sync.
```

Exit code 1, from `sqd account token`. The account is written another way, such as `acme-2 = {agent = "claude"}` under
`[account]`. The file is as it was, and a token you just stored stays in the store.

**Fix:** open the file `sqd profile path` names, set the three keys (see [the profile](profile.md#a-token-that-lasts-a-year)),
then run `sqd sync`.

**Check:** `sqd sync --dry-run`

### `account.in_profile`

```text
error: account "acme-claude" is still in the profile
  Remove it from the profile and run sqd sync before purging its directory.
  Run: sqd account remove acme-claude
```

Exit code 1 (from `sqd account purge`). Purge deletes the folder of an account that is no
longer in the profile; this one still is.

**Fix:** run `sqd account remove <name>`, which names the workspaces that still use the account,
then `sqd sync`, then purge.

**Check:** `sqd account purge <name> --dry-run`

### `auth.refused`

```text
warning: acme-claude-2 is refused by Claude Code: plan ended or no seat
  Every session on it stops at its first turn, so squadrn no longer offers it.
  Ask whoever pays for the account. A session that works on it clears this.
```

Exit code 3 (from `sqd doctor`). The last session on the account stopped with an error about the account itself: its plan ended or you have
no seat in the organization, it is on hold, or a payment is due. Its sign-in can be fine. squadrn leaves the account out of what it offers
and of `pick = "least-used"`.

**Fix:** ask the owner of the plan. When the account works again, run one session on it by name, `sqd run claude --account <name>`: its
first answer clears the mark.

**Check:** `sqd use`

### `auth.sign_in_refused`

```text
warning: acme-claude-2 is refused by Claude Code: its sign-in
  Every session on it stops at its first turn, so squadrn no longer offers it.
  Run: sqd account login acme-claude-2
```

Exit code 3 (from `sqd doctor`). The server did not accept the sign-in of the account: it was revoked or replaced.

**Fix:** run the command shown. For an account that signs in with a token it is `sqd account token <name>`.

**Check:** `sqd use`

### `auth.signed_out`

```text
error: acme-claude is not signed in
  Sessions in this workspace would ask to sign in.
  Run: sqd account login acme-claude
```

Exit code 3 (from `sqd doctor`).

**Fix:** run `sqd account login <name>`. It runs the agent's own sign-in in the account's
folder; squadrn never sees your password or token.

**Check:** `sqd doctor`

### `auth.mismatch`

```text
error: acme-claude is signed in with a claude.ai subscription, profile says api-key
  The two methods bill and handle data differently.
  Run: sqd account login acme-claude
```

Exit code 3 (from `sqd doctor` and `sqd account login`). The account signed in with another
method than its `auth` key says: for example a subscription sign-in for an account declared
`api-key`.

**Fix:** sign in again with the right method, or correct `auth` (and `plan`) in the profile
if the profile is wrong.

**Check:** `sqd doctor`

### `auth.plan_mismatch`

```text
warn  claude   acme-claude is on the max plan, profile says team
               auth.plan_mismatch  Run: sqd profile path
```

Exit code 3 (from `sqd doctor`). `claude auth status` reports the plan the account is signed
in on, and it differs from `plan` in the profile. The plan picks the `[tier.claude.<plan>]`
table, so subagents and the gate would run the models of the other plan.

**Fix:** set `plan` in the account's table to the plan it is on, or remove `plan` to use the
default models of every tier; commit, then `sqd sync`. If the account signed in to the wrong
organization, sign in again with `sqd account login <name>`.

**Check:** `sqd doctor`

### `auth.identity_mismatch`

```text
error: acme-claude is signed in as me@personal.example, profile expects dev@acme.com
  The account may have been signed in with the wrong browser session.
  Run: sqd account login acme-claude
```

Exit code 3 (from `sqd doctor` and `sqd account login`). The account's `identity` key names
an email, and the agent reports another one. This usually means the browser was signed in to
another account during sign-in.

**Fix:** sign out in the browser (or use a private window), then run `sqd account login`
again. squadrn passes `identity` to `claude auth login --email`.

**Check:** `sqd doctor`

### `auth.expiring`

```text
warning: the sign-in of acme-claude ends on 2026-12-14
  Sessions will ask to sign in again after that day.
  Run: sqd account login acme-claude
```

Exit code 3 (from `sqd doctor`). The sign-in ends within seven days.

**Fix:** sign in again before that day.

**Check:** `sqd doctor`

### `auth.token_missing`

```text
error: acme-2 has no token at pass:claude/acme-2
  An oauth-token account does not start without its token, and /login would not replace it.
  Run: sqd account token acme-2
```

Exit code 1 when `claude` starts, and from `sqd account add`, `sqd account token` and `sqd account login`; `sqd doctor`
reports it too, and `sqd sync` and `sqd use` warn. The account has `auth = "oauth-token"`, and there is nothing where its
`secret` points on this machine. The secret store is not part of the profile: each machine needs the token.

**Fix:** run `sqd account token <name>`. If the token is stored under another name, correct `secret` in the profile.

**Check:** `sqd doctor`

### `auth.token_malformed`

```text
error: what is at pass:claude/acme-2 is not a token of claude setup-token
  It is too short, or has a space or another character that no token has.
  Run: sqd account token acme-2
```

Exit code 1, from `sqd account token`, `sqd account add` and `sqd account login`; the profile stays as it was. `pass` and the
Keychain ask for a "password": they mean the token, and not the password that opens the store.

**Fix:** run `sqd account token <name>` and paste the whole line that `claude setup-token` printed, twice. If you typed
a password there, and `claude` ran with it, change that password: it was sent to Anthropic in place of the token.

**Check:** `sqd account login <name>`

### `auth.token_expiring`

```text
warning: the token of acme-2 ends on 2027-12-31
  After that day its sessions fail; /login helps only the session it runs in.
  Run: sqd account token acme-2
```

Exit code 3 (from `sqd doctor`); `sqd sync` and `sqd use` warn too. The `secret_expires` you noted is less than
thirty days away.

**Fix:** run `sqd account token <name>` to store a new one.

**Check:** `sqd doctor`

### `auth.token_ended`

```text
warning: the token of acme-2 ended on 2027-12-31
  Its sessions fail until it has a new one; /login helps only the session it runs in.
  Run: sqd account token acme-2
```

Exit code 3 (from `sqd doctor`); `sqd sync`, `sqd use` and `claude` itself warn too, and the session starts all the same.
Claude Code then says "Please run /login". That signs in one session; the next one gets the ended token again.

**Fix:** run `sqd account token <name>`. If the token still works, correct `secret_expires` with
`sqd account token <name> --expires <day>`.

**Check:** `sqd doctor`

### `auth.stored_login`

```text
warning: acme-2 signs in with a token, and its folder also holds a login
  A claude started without squadrn would use that login without a word.
  Run: sqd account logout acme-2
```

Exit code 3 (from `sqd doctor`). The account has `auth = "oauth-token"`, and an earlier
`claude auth login` left a sign-in in its folder. Sessions squadrn starts use the token.

**Fix:** sign the stored login out. The token is not touched.

**Check:** `sqd doctor`

### `auth.wrong_config_dir`

```text
error: claude reads ~/.claude instead of the directory of acme-claude
  Something overrides CLAUDE_CONFIG_DIR, so sessions would use another sign-in.
  Run: sqd which claude
```

Exit code 3 (from `sqd doctor`). `claude auth status` reports a configuration folder other
than the account's. Something between the shim and Claude Code changes `CLAUDE_CONFIG_DIR`,
such as a wrapper script or a shell function named `claude`.

**Fix:** check `sqd which claude` and `type claude`; remove the wrapper or function, or
make it keep `CLAUDE_CONFIG_DIR`.

**Check:** `sqd doctor`

### `auth.wif_incomplete`

```text
error: acme-claude-ci lacks ANTHROPIC_IDENTITY_TOKEN_FILE for Workload Identity Federation
  The agent cannot sign in without it.
  Set it in the environment of the CI job.
```

Exit code 3 (from `sqd doctor`). An account with `auth = "wif"` needs its federation
variables in the environment (for Claude: `ANTHROPIC_FEDERATION_RULE_ID`,
`ANTHROPIC_ORGANIZATION_ID`, `ANTHROPIC_SERVICE_ACCOUNT_ID`, `ANTHROPIC_WORKSPACE_ID`,
`ANTHROPIC_IDENTITY_TOKEN_FILE`; for Codex: `OPENAI_FEDERATION_RULE_ID`,
`OPENAI_IDENTITY_TOKEN_FILE`), and the token file must exist. None of them is a secret.

**Fix:** set the missing variable in the CI job.

**Check:** `sqd doctor` in the job.

### `secret.unresolved`

```text
error: secret pass:openai/acme-ci could not be resolved
  The pass backend returned an error; no value was printed.
  Unlock the backend or fix the reference in squadrn.toml; sqd secret check tests it.
```

Exit code 3 from `sqd secret check`; 1 from a command that needs the secret. The reference
in an account's `secret` key could not be read: the entry does not exist, the store is
locked, or the backend program (`pass`, `security`, `op`) is missing or asked for a sign-in.
squadrn never prints the value.

For an account with `auth = "oauth-token"`, `claude` itself stops with this error, since it has no other
sign-in to use. The token is there; a missing one is [`auth.token_missing`](#authtoken_missing). In a background session there is nobody to type a passphrase, so a locked `pass` store fails
at once: open it in a terminal (`pass show <name> >/dev/null`), then try again.

**Fix:** read the entry with the backend yourself (`pass show openai/acme-ci`,
`op read …`), unlock the store or sign in to 1Password, and correct the reference in the
profile if it is wrong.

**Check:** `sqd secret check`

## Files on this machine

### `state.locked`

```text
error: another squadrn command is changing this machine
  Only one command that writes files can run at a time.
  Wait for it to finish, then run the command again.
```

Exit code 1. Another command that writes files (`sync`, `init`, `profile pull`, `use`, an `account`,
`workspace`, `ide` or `self uninstall` command) held the lock for 10 seconds. The lock is released when
that process ends, even if it crashes.

**Fix:** wait for the other command, or end it, then run yours again.

**Check:** run the command again.

### `state.pending`

```text
warning: an interrupted run left 2 changes unfinished
  The next command that writes files finishes them first.
  Run: sqd sync
```

Exit code 3 (from `sqd doctor`). A write command stopped in the middle (a crash, a power
loss). Its plan is kept in a journal, and the next write command completes it before doing
anything else.

**Fix:** run `sqd sync`.

**Check:** `sqd doctor`

### `state.journal_pending`

```text
error: ~/.local/state/squadrn/journal.json is left from an interrupted run
  squadrn finishes an interrupted run before it plans a new one, and this one is not finished yet.
  Run: sqd sync
```

Exit code 1. A write command found the journal of an earlier run that stopped in the middle
still there when it was about to write its own plan, so it changed nothing. Every write
command finishes the journal and removes it first; one still there means the state folder
could not be written.

**Fix:** run `sqd sync`, which finishes the interrupted run and reports what stops it. Fix
that cause, then run the command again.

**Check:** `sqd doctor` no longer reports `state.pending`.

### `state.invalid`

```text
error: ~/.local/state/squadrn/manifest.json is not valid squadrn state
  squadrn could not read it, so nothing was changed.
  Move the file aside to start a new one; squadrn then forgets the changes it recorded there.
```

Exit code 1. `manifest.json` or `journal.json` in `~/.local/state/squadrn` is damaged or was
written by a newer squadrn.

**Fix:** if you downgraded squadrn, install the newer version again. Otherwise move the file
aside (keep it for a bug report) and run `sqd sync`, which plans from the files on disk.

**Check:** `sqd doctor`

### `state.io_failed`

```text
error: could not write ~/.local/share/squadrn/workspaces/acme/settings.json: permission denied
  squadrn stopped there and recorded any changes it had already made.
  Fix the cause above, then run the command again.
```

Exit code 1. The system refused a read, write, delete or folder creation: no permission, a
full disk, a read-only file system, or a closed output.

**Fix:** fix the cause in the reason, then run the command again. Changes made before the
failure are recorded, so running it again continues from there.

**Check:** run the command again.

### `state.file_changed`

```text
error: ~/.local/share/squadrn/accounts/claude/acme-claude/settings.json changed while squadrn was applying the plan
  It was saved after the plan was made, so squadrn left it as it is.
  Run the command again to plan from the current content.
```

Exit code 1. Another program (often the agent itself, or an editor) saved the file between
planning and writing.

**Fix:** run the command again.

**Check:** `sqd sync --dry-run` shows the remaining changes.

### `state.symlink`

```text
error: ~/.claude/settings.json is a symbolic link
  squadrn does not change linked files yet, so it changed nothing.
  Replace the link with a regular file to let squadrn manage it.
```

Exit code 1. A file squadrn needs to change is a symbolic link, for example from a dotfiles
manager.

**Fix:** replace the link with a copy of its target, or leave this file out of the dotfiles
manager.

**Check:** run the command again.

### `state.core_missing`

```text
error: plugin files for squadrn 1.2.0 are missing or out of date
  The shim unpacks them when a session starts; sqd sync writes them now and shows any error.
  Run: sqd sync
```

Exit code 1 from the shim; a warning of `sqd doctor`, which says `not unpacked yet` when no
session or sync has written this version's folder. After an upgrade, the shim unpacks the
plugin for the new version on first use; when it could not, the cause is usually permissions
or a full disk under `~/.local/share/squadrn`.

**Fix:** run `sqd sync`, which reports the underlying error.

**Check:** `sqd doctor`

### `state.anchor_stale`

```text
warn  state  ~/.local/share/squadrn/dirs.json is missing or out of date
             state.anchor_stale  Run: sqd sync
```

A warning of `sqd doctor`. `sqd sync` records squadrn's folders in `dirs.json`, so a session
that a tool starts with its own `HOME`, such as a code review or eval run, still finds the
profile through its account. Without the record such a session stops with
`profile.not_found` naming a path under that other `HOME`. The record is missing before the
first sync after an upgrade, and out of date after you change `SQUADRN_HOME` or an
`XDG_*_HOME` variable.

**Fix:** run `sqd sync`.

**Check:** `sqd doctor`

## Known limits

Some behavior has no error code, because squadrn does not see it or does it on purpose. The
[README](../README.md#known-limits) lists every known limit; these seven look like bugs:

- **`claude -p` ignores the repository's `CLAUDE.md`, skills and `.claude/settings.json`.** With `-p`, or without a
  terminal on stdout, the shim adds `--setting-sources user`, so a repository you did not write cannot run its hooks or
  send your token elsewhere where nobody is asked about it. The workspace's settings still apply. For repositories of your
  own, set [`trust_repos`](profile.md#settings-of-your-own-and-scripts), or pass `--setting-sources user,project`.
- **`sqd` in a session says that an account cannot be checked.** The sandbox hides sign-in files, and the agent then answers that
  nobody is signed in. Run the command in your own terminal to know (ADR 0088).
- **Claude asks before it runs the tests, though `toolchains` allows them.** The command asked to run outside the sandbox, where
  `toolchains` does not allow it. Answer no, and Claude can run it in the sandbox.
- **A session dispatched from agent view with `@<repo>` runs with the wrong account.** When
  the dispatching session was started with your default `~/.claude`, outside squadrn, the
  new session has no launcher and no workspace guard. Start the session from the workspace
  folder with `claude` instead.
- **`git push` over SSH, `aws` or `gcloud` says you are not signed in, only inside Claude
  Code.** Since Claude Code 2.1.341 the sandbox, which squadrn turns on, hides `~/.ssh` keys,
  `~/.aws`, `~/.config/gcloud` and other saved logins from sandboxed commands; Git over HTTPS
  and `gh` are not affected. Claude Code's docs say to add the path to
  `sandbox.filesystem.allowRead` in your user settings: for a squadrn session that is the
  account's `settings.json` under `~/.local/share/squadrn/accounts/claude/<account>/`, not
  `~/.claude/settings.json`. Every sandboxed command in that account can then read the file.
  For Git over SSH, the host also has to be allowed with no port; Claude Code's
  [Troubleshoot Bash sandboxing](https://code.claude.com/docs/en/sandbox-troubleshooting.md)
  lists the other fixes.
- **A session resumed by hand on another account.** `sqd use --continue` resumes as a copy in
  the new account (`--fork-session`, ADR 0053). Running `claude --resume` yourself on a
  session of another account makes Claude Code ask whose session it is. Pick **Copy to … and
  continue**. **Change login** signs the folder of the account you switched to in again. If
  you sign in there as the old account, both folders hold the same sign-in. `sqd doctor`
  catches that only when the account has an `identity` key (`auth.identity_mismatch`), or a
  `plan` that differs from the new sign-in (`auth.plan_mismatch`). To undo it, run
  `sqd account login <account>` with the right account.
- **A background session in one workspace is refused or checked as another.** Two
  workspaces that share one Claude account share its background service, and a session it
  starts may carry the first workspace's `SQUADRN_WORKSPACE`. This is not verified yet; give
  each workspace that uses `claude --bg` its own account.

## Report a bug

When an entry does not help, or for `internal.unexpected`:

1. Run `sqd doctor --report > report.md`. It replaces account, workspace and client names,
   folders and emails, and has no secret values; read it once before you share it.
2. Open an issue at <https://github.com/hoangthaininh/squadrn-cli/issues> with the command
   you ran, its output, and `report.md`.

Report security problems privately instead; see [SECURITY.md](../SECURITY.md).
