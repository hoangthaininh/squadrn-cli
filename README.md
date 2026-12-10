# squadrn

`squadrn` (short command `sqd`) binds project folders to Claude Code and Codex accounts on
macOS and Linux. Work for a client runs with the client's account and rules, your own
projects with your own, and you keep typing `claude` and `codex` as before.

squadrn is an independent project. It is not affiliated with, endorsed by or sponsored by
Anthropic or OpenAI. "Claude" and "Claude Code" refer to Anthropic's products and "Codex" to
OpenAI's. squadrn starts the official binaries that you install and sign in to yourself; it
never reads, copies or brokers their credentials and never calls a model API.

> **Status:** 0.x pre-release for a small group of early users. Commands, flags and files may
> still change between versions; see the release notes before upgrading.

## Install

squadrn has only pre-releases so far. Install one by its version, listed on the
[releases page](https://github.com/hoangthaininh/squadrn-cli/releases):

```sh
curl -fsSL https://github.com/hoangthaininh/squadrn-cli/releases/download/v0.1.0-rc.1/install.sh | SQUADRN_VERSION=0.1.0-rc.1 sh
```

Once 0.1.0 is out, the latest stable release installs without a version, and Homebrew works
on macOS:

```sh
curl -fsSL https://github.com/hoangthaininh/squadrn-cli/releases/latest/download/install.sh | sh
brew install hoangthaininh/tap/squadrn
```

The script installs `~/.local/bin/squadrn` and an `sqd` link, without `sudo`. When
`~/.local/bin` is not on your `PATH`, as on a stock macOS, it prints the `export PATH=…` line
to add to your shell's startup file. To read it first, download `install.sh`, read it, then
run `sh install.sh`.

When `cosign` is installed, the script checks that `checksums.txt` was signed by this
repository's release workflow at the release's tag; it always checks the archive against
`checksums.txt`, and installs nothing when either check fails. `SQUADRN_VERSION` picks a
version, `SQUADRN_INSTALL_DIR` another folder. [SECURITY.md](SECURITY.md#verify-a-release)
shows how to verify a release by hand.

To update, run the install command again (with the new `SQUADRN_VERSION` for a
pre-release), or `brew upgrade squadrn`. To remove squadrn and restore every file it changed,
run `sqd self uninstall` (`--purge` also deletes the account folders).

A binary downloaded with a browser carries macOS's quarantine flag; clear it with
`xattr -d com.apple.quarantine ~/.local/bin/squadrn`.

## Quick start

```sh
sqd init --template                  # folders, a committed template profile, the shims, PATH
sqd account add claude personal-claude --auth subscription --plan max
sqd workspace add personal --dir ~/code --claude personal-claude
sqd sync                             # write account and workspace settings
sqd account login personal-claude    # the agent's own sign-in, in the account's folder
sqd doctor                           # check the machine and every workspace
```

Open a new shell after `init`. Now `claude` in `~/code` runs with `personal-claude`, and
`sqd which claude` shows which account a folder uses. [Getting started](docs/getting-started.md)
walks through each step, sharing the profile through your own Git repository, and setting up
another machine with `sqd init --profile <git-url>`.

## How it works

- **Profile.** `squadrn.toml`, in a Git repository you own, lists accounts, workspaces
  (folder trees) and per-workspace agent settings. It holds data only: no secrets, no code.
- **Shims.** `claude` and `codex` on your `PATH` are links to squadrn. When you start an agent,
  squadrn finds the workspace of the current folder, points the agent at that account's
  configuration folder (`CLAUDE_CONFIG_DIR`, `CODEX_HOME`), removes stray credential
  variables, adds the workspace's settings, and replaces itself with the real binary.
- **Sync.** `sqd sync` writes the account and workspace settings from the profile: safety
  rules, sandbox, allowed commands and domains, models, and a plugin whose hooks guard
  commands and keep sessions in their workspace. It shows a plan and asks before writing,
  and records every change so `sqd self uninstall` can undo it.

Nothing is written into your project repositories.

## Known limits

- **Editors.** The Claude Code extension for VS Code and its forks starts its own copy of
  Claude Code, not the `claude` on `PATH`. `sqd ide vscode install` routes it through squadrn
  with `claudeCode.claudeProcessWrapper`. Which folder each editor starts the wrapper in, and
  how it passes the binary, has not yet been checked on a real machine for VS Code, Cursor
  and Windsurf. Other IDEs are not covered.
- **Deep links.** Sessions opened from `claude-cli://` links go around squadrn. squadrn stops
  new registrations of the handler, but one registered earlier still works.
- **Agent versions.** Each release is tested with a range of Claude Code and Codex versions
  and accepts newer ones up to a ceiling: the next minor release of Claude Code, five minor
  releases ahead for Codex. `sqd version` prints both. With an agent outside the accepted
  range, `sqd sync` stops: update an older agent, or pass `--force` for one at the ceiling
  or past it.
- **Shells.** The `PATH` line is written for bash and zsh. In fish, add the shims folder
  yourself: `fish_add_path ~/.local/share/squadrn/shims`.
- **Platforms.** macOS and Linux on amd64 and arm64. No Windows.

## Documentation

- [Getting started](docs/getting-started.md): from a clean machine to a first workspace.
- [The profile](docs/profile.md): every key of `squadrn.toml` and `config.toml`.
- [Troubleshooting](docs/troubleshooting.md): one entry per error code.
- [Command reference](docs/reference/sqd.md): the help of every command; [JSON output](docs/troubleshooting.md#json-output) describes what `--json` prints.
- [Decisions](docs/adr/README.md): why squadrn works the way it does.
- [Security](SECURITY.md) and [contributing](CONTRIBUTING.md).

## Build from source

Requires the Go version declared in `go.mod`.

```sh
make install-local   # installs squadrn and an sqd link next to it
sqd version
```

## License

[Apache-2.0](LICENSE)
