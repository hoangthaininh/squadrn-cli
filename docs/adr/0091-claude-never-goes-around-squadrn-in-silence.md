# 0091. `claude` never goes around squadrn in silence

## Context

squadrn promises the right account for each folder. It keeps that only while `claude` on `PATH` is its shim. In two cases another
`claude` runs, on `~/.claude`, and nothing says so.

**A login bash.** `sqd init` adds its line to `~/.bashrc` on Linux. A terminal inside tmux, a session over SSH and `bash -l` are login
shells: they read `~/.profile`, or `~/.bash_profile` or `~/.bash_login` when there is one. The `~/.profile` of Debian and Ubuntu reads `~/.bashrc`
first and puts `~/.local/bin` in front of `PATH` after that, and there Claude Code's own installer puts `claude`.

Tried on 2027-01-02 in a new home with the startup files of Ubuntu and `claude` in `~/.local/bin`:

| Startup files | `bash -i` | `bash -l` | tmux | `bash -lc` |
| --- | --- | --- | --- | --- |
| The line in `~/.bashrc`, as today | squadrn | **around it** | **around it** | **around it** |
| The line in `~/.bashrc` and at the end of the login file | squadrn | squadrn | squadrn | squadrn |
| The line in the login file only | no `claude` | squadrn | squadrn | squadrn |
| The line in `~/.profile` while bash reads `~/.bash_profile` | squadrn | **around it** | **around it** | **around it** |

zsh, which reads `~/.zshrc` in every interactive shell, is right in a terminal, over SSH and in tmux.

On macOS `sqd init` writes `~/.bash_profile`, also where the user has only `~/.profile`. bash then no longer reads that one.

**A binary that is gone.** The shims are links to squadrn. After `brew uninstall`, or when the file was moved or deleted, the links lead
nowhere. bash, zsh and dash all pass over such a link and run the next `claude` on `PATH`, with exit code 0.

## Decision

### The line goes where bash looks

For bash, `sqd init` adds the same line at the end of two files: `~/.bashrc`, and the login file, which is the first of `~/.bash_profile`,
`~/.bash_login` and `~/.profile` that exists. With none, it makes `~/.profile`. A login file that reads `~/.bashrc` and leaves `PATH` alone
after that, as the one of Fedora, needs no line. On macOS only the login file gets the line, as today, but
an existing one. One question covers both:

```text
The shims need this line in ~/.bashrc and ~/.profile:
  export PATH="$HOME/.local/share/squadrn/shims:$PATH"
? Add this line to ~/.bashrc and ~/.profile? [Y/n]
```

Running `sqd init` again adds only what is missing, and `sqd self uninstall` takes both out. The folder can then be on `PATH` twice, which
changes nothing.

`sqd doctor` warns with the new code `shim.login_shell` when `SHELL` is bash and its login file does not put the shims first, fixed by
`sqd init`. It reads the file and starts no shell: a startup file may start tmux or ask something.

### A shim that says when squadrn is gone

`claude` and `codex` in the shim folder become small scripts. They start squadrn when it is there, and otherwise stop with exit code 127:

```text
error: squadrn is gone from ~/.local/bin/squadrn, so claude did not start
  Without it claude could run on another account than the one of this folder.
  Install squadrn again, or run rm -r ~/.local/share/squadrn/shims to stop using it.
```

`sqd sync` and `sqd init` replace the links. Until then links go on working. When squadrn looks for the real agent on `PATH`, it passes over such a
script, also one of another squadrn home.

## Consequences

- For a bash user, a session in tmux or over SSH runs on the account of its folder.
- Someone who removed squadrn with a package manager has to remove the shims too. They learn it at the first `claude` instead of never.
- Each start of `claude` takes 0.4 ms longer on Linux, 2.9 ms instead of 2.6 ms until the agent runs, for the shell that reads the script.
- Going back to a version before this one leaves scripts that it does not know. `sqd self uninstall` before, or removing the two files and
  `sqd sync` after, puts links back.
- `bash -c` and `zsh -lc`, as in cron or `ssh host claude`, read none of these files. There `sqd run claude` is the way, and the docs say so.
- The line is for the shell in `SHELL`. Someone who also uses another one runs `SHELL=/bin/bash sqd init`.
- The `claude-ide` link for editors stays a link: an editor says itself that the program is gone.

## Rejected

- **The line in `~/.profile` alone.** A terminal window of most Linux desktops opens a shell that does not read it.
- **Asking a login shell of the user what `claude` is,** in `sqd doctor`. That runs all of their startup files.
- **`~/.zshenv` for zsh.** It is read before `/etc/zprofile`, which on macOS puts the system's folders first again.
- **A second folder on `PATH` that only says squadrn is gone.** It costs no time, but every user would have to change their line.
- **A copy of squadrn in its data folder for the shims.** Sessions would go on with a squadrn the user removed, or with an old one after
  an update.
- **Going on with a warning when squadrn is gone.** The session would still run on the wrong account, and its screen clears the warning.

## Status

Accepted. Changes part of ADR 0015 and ADR 0025.
