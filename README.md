# squadrn

[![ci](https://github.com/hoangthaininh/squadrn-cli/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/hoangthaininh/squadrn-cli/actions/workflows/ci.yml)
[![release](https://img.shields.io/github/v/release/hoangthaininh/squadrn-cli?include_prereleases&sort=semver)](https://github.com/hoangthaininh/squadrn-cli/releases)
[![license](https://img.shields.io/github/license/hoangthaininh/squadrn-cli)](LICENSE)

**Run Claude Code and Codex on the right account for each folder.**

You have more than one account: your employer's, a client's, your own. squadrn (short command `sqd`) knows which folder uses which, and
you keep typing `claude` and `codex` as before:

```text
$ cd ~/work/acme && claude      # runs on acme-claude, with the settings you gave that folder
$ cd ~/code && claude           # runs on personal-claude
```

It also lists the open sessions and the limits of all your accounts, and carries a conversation on to another account when one runs out. It
runs on macOS and Linux. squadrn is an independent project, [not affiliated with Anthropic or OpenAI](#license).

> **Status:** 0.x pre-release for a small group of early users. Commands, flags and files may
> still change between versions; see the release notes before upgrading.

## Do you need it?

**With one account, no.** Claude Code does what you need by itself.

**With two accounts and a clear split, an alias is enough.** Claude Code's docs show [how to stay signed in to
both](https://code.claude.com/docs/en/authentication#log-in-with-multiple-accounts):

```sh
alias claude-work='CLAUDE_CONFIG_DIR=~/.claude-work claude'
```

squadrn is for when picking the account by hand goes wrong, or costs time:

| | Alias | squadrn |
| --- | --- | --- |
| Which account runs | the one you type | the one of the folder you are in, also for sessions an agent or an editor starts |
| An account hits its limit | sign in or start over with another | `sqd use --next --continue` carries the conversation on |
| Open sessions and limits | per account | `sqd ps` and `sqd usage`, all accounts |
| A second piece of work at the same time | name, folder and account by hand | `sqd start payments-api`, in a worktree of its own |
| The same setup on another machine | copy it | one Git repository, each change shown before it applies |
| Claude Code and Codex | separate | one profile, one set of commands |

What it costs:

- **More to learn:** a profile, workspaces, accounts and `sqd sync`.
- **Stricter defaults:** Claude Code's sandbox is on, its mode that skips permission prompts is off, and a hook stops
  common destructive commands such as a force push. They suit work code more than a weekend project, and [each workspace can have
  fewer](docs/profile.md#safety-levels).
- **An account starts clean.** Your skills, `CLAUDE.md` and MCP servers in `~/.claude` are not in it unless you [bring
  them in](docs/profile.md#accountname). For one account of your own, on Linux, squadrn can [use `~/.claude`
  itself](docs/profile.md#your-own-claude-as-an-account), sign-in and history included.
- **A program in front of every session.** It adds about 3 ms to a start, is young, and must keep up with weekly
  releases of the agents. `SQUADRN_DISABLE=1 claude` goes around it, and `sqd self uninstall` undoes it.

## Install

The stable channel, with the install script or with Homebrew on macOS:

```sh
curl -fsSL https://github.com/hoangthaininh/squadrn-cli/releases/latest/download/install.sh | sh
brew install hoangthaininh/tap/squadrn
```

Stable is a release that has been out for about a week without a known regression. To get
every release as soon as it ships, use the latest channel instead:

```sh
curl -fsSL https://github.com/hoangthaininh/squadrn-cli/releases/latest/download/install.sh | sh -s latest
brew install hoangthaininh/tap/squadrn@latest
```

The two casks conflict: to switch, `brew uninstall` one and `brew install` the other.
Pre-releases are in neither channel. Pick one on the
[releases page](https://github.com/hoangthaininh/squadrn-cli/releases); its notes show the
exact command, which has this form:

```sh
curl -fsSL https://github.com/hoangthaininh/squadrn-cli/releases/download/v<version>/install.sh | SQUADRN_VERSION=<version> sh
```

The script installs `~/.local/bin/squadrn` and an `sqd` link, without `sudo`. When
`~/.local/bin` is not on your `PATH`, as on a stock macOS, it prints the `export PATH=…` line
to add to your shell's startup file. On an Apple silicon Mac it installs the arm64 build,
even from a shell running under Rosetta. To read the script first, download `install.sh`, read
it, then run `sh install.sh`.

When `cosign` is installed, the script checks that `checksums.txt` was signed by this
repository's release workflow at the release's tag; it always checks the archive against
`checksums.txt`, and installs nothing when either check fails. `SQUADRN_CHANNEL` picks the
channel like the argument, `SQUADRN_VERSION` a version, `SQUADRN_INSTALL_DIR` another folder.
Neither channel replaces a newer squadrn with an older one, as stable would over latest: the
script stops and prints the commands to choose from. `SQUADRN_VERSION` installs any version. [SECURITY.md](SECURITY.md#verify-a-release)
shows how to verify a release by hand.

To update, run the install command again (with the new `SQUADRN_VERSION` for a
pre-release), or `brew upgrade squadrn` (`squadrn@latest` for the latest channel). To remove squadrn and restore every file it changed,
run `sqd self uninstall` (`--purge` also deletes the account folders).

A binary downloaded with a browser carries macOS's quarantine flag; clear it with
`xattr -d com.apple.quarantine ~/.local/bin/squadrn`.

## Quick start

```sh
cd ~/code
sqd init        # asks a few questions: a Claude account, this folder as a workspace,
                # then syncs and signs you in; Enter takes the default at each one
```

Without a team profile, answer Enter at the profile URL question to start from a template.
To do the same in a script, or step by step:

```sh
sqd init --template --yes
sqd account add claude personal-claude --yes
cd ~/code && sqd workspace add personal --yes   # this folder, the only account
sqd sync --yes
sqd account login personal-claude                 # the agent's own sign-in
```

Open a new shell after `init`. Tab then completes commands, flags and your account and
workspace names, each with a short description. Now `claude` in `~/code` runs with
`personal-claude`, and `sqd which claude` shows which account a folder uses:

```text
$ cd ~/code && sqd which claude
claude runs with account personal-claude of workspace personal.
workspace  personal
account    personal-claude
settings   ~/.local/share/squadrn/workspaces/personal/settings.json
env        SQUADRN_WORKSPACE=personal
           CLAUDE_CONFIG_DIR=~/.local/share/squadrn/accounts/claude/personal-claude
           …
```

 [Getting started](docs/getting-started.md)
walks through each step, sharing the profile through your own Git repository, and setting up
another machine with `sqd init --profile <git-url>`.

`sqd sync` gives each Claude account a status line that shows the workspace, the account and,
on claude.ai plans, how much of the 5-hour and 7-day limits it has used, such as
`personal (personal-claude) · 5h 87% ↻14:30 · 7d 41%`. A window at or above `usage_warn` in
`config.toml` (85 unless set) is marked `⚠`. If an account already has a `statusLine` of your
own, sync leaves it alone, and that account has no usage readings. `sqd usage` lists the last
reading of every account, so you can pick one with room left. When a turn stops on a rate
limit, the terminal shows a notification with the account to switch to, and the account is
marked limited until its reset. Nothing is asked of Anthropic: a reading is as recent as the account's last
session.

A session keeps its account, also at a limit. Which account a new session starts on changes only when you say so, with `sqd use`, or in a
workspace where you set [`pick = "least-used"`](docs/profile.md#workspacename), which takes the one with the most room.

## How it works

- **Profile.** `squadrn.toml`, in a Git repository you own, lists accounts, workspaces
  (folder trees) and per-workspace agent settings. It holds data only: no secrets, no code.
- **Shims.** `claude` and `codex` on your `PATH` are small scripts that start squadrn. When you start an agent,
  squadrn finds the workspace of the current folder, points the agent at that account's
  configuration folder (`CLAUDE_CONFIG_DIR`, `CODEX_HOME`), removes stray credential
  variables, adds the workspace's settings, and replaces itself with the real binary.
- **Sync.** `sqd sync` writes the account and workspace settings from the profile: safety
  rules, sandbox, allowed commands and domains, models, and a plugin whose hooks guard
  commands and keep sessions in their workspace. It shows a plan and asks before writing,
  and records every change so `sqd self uninstall` can undo it.
- **Your sign-ins.** You install the agents and sign in to them yourself, and squadrn starts those official binaries. It does not read or
  copy the sign-ins they store, and never calls a model API. An API key or a token that you keep in a secret store of your own, such as
  `pass` or the macOS Keychain, goes from there to the agent when it starts or asks for it. squadrn writes it nowhere.

squadrn itself leaves nothing in your project repositories. While a [gate](docs/profile.md#workspacenamegate) runs in its sandbox, it holds the
place of a missing `.claude` or `.git` with an empty folder, and takes it away after. The handoff command of its
plugin, `/squadrn-core:handoff`, run only when you ask for it, writes `HANDOFF.md` at the
repository root and keeps it out of commits through `.git/info/exclude`.

## Known limits

- **Files are not kept apart.** squadrn picks the account, settings and history folder of a session. It does not stop a
  session from reading your other folders, or the conversations of your other accounts: every agent runs as you,
  within its own permissions and sandbox. Where work must be kept apart, use another user account or machine.
- **Nets, not walls.** The hook reads each shell command and stops the common destructive ones. A script that holds such a command, or one put
  together from variables, gets past it. Behind it stands Claude Code's sandbox, which covers shell commands only: Claude's own Read and Edit
  tools follow permission rules, and a command you let out of the sandbox has your full access. The rules against reading `.env*`,
  `*.pem` and `*.key` hold for Claude's tools, and the hook stops the usual readers such as `cat`; on Linux another program can still read
  such a file in a subfolder.
- **Editors.** The Claude Code extension for VS Code and its forks starts its own copy of
  Claude Code, not the `claude` on `PATH`. `sqd ide vscode install` routes it through squadrn
  with `claudeCode.claudeProcessWrapper`. Which folder each editor starts the wrapper in, and
  how it passes the binary, has not yet been checked on a real machine for VS Code, Cursor
  and Windsurf. Other IDEs are not covered. With any process wrapper set, Claude cannot see
  the editor's terminal commands or open tabs.
- **Deep links.** Sessions opened from `claude-cli://` links go around squadrn. squadrn stops
  new registrations of the handler, but one registered earlier still works.
- **Sessions started outside squadrn.** Your default `~/.claude` has no launcher and no core
  plugin. A session started there, for example with `SQUADRN_DISABLE=1` or from a folder
  outside every workspace, can dispatch a session into a workspace folder from agent view
  with `@<repo>`; that session runs with your personal account and without the workspace
  guard.
- **Background sessions.** Two workspaces that share one Claude account share its background
  service, and a background session (`claude --bg`) started in the second workspace may
  carry the first one's `SQUADRN_WORKSPACE`, so the workspace guard checks it against the
  wrong workspace. This is not verified yet; until it is, give each workspace that uses
  background sessions its own account.
- **Year-long tokens.** An account with `auth = "oauth-token"` starts with a token from `claude setup-token`, so it needs no
  browser sign-in every few weeks. It has no Remote Control and no claude.ai connectors, and squadrn cannot tell whose
  token it is ([how to set one up](docs/profile.md#a-token-that-lasts-a-year)).
- **Remote Control.** `claude remote-control` reads the workspace's settings once, when it starts.
  After `sqd sync` changes them, restart it: until then it starts no new session. It needs Claude
  Code 2.1.321 or later in a workspace.
- **Scripts.** `claude -p`, and any `claude` without a terminal on stdout, loads nothing a repository brings: no settings,
  `CLAUDE.md`, skills, hooks or MCP servers. Nobody is asked there whether to trust it. For repositories of your own, set
  [`trust_repos`](docs/profile.md#settings-of-your-own-and-scripts). Sessions an editor extension starts follow the editor.
- **Gateways.** An account that signs in with a subscription or a token does not take `ANTHROPIC_BASE_URL` from your shell. Put
  the address of a gateway in the `env` of the account's own `settings.json`.
- **Saved logins in sandboxed commands.** squadrn turns Claude Code's sandbox on, and since
  Claude Code 2.1.341 sandboxed commands cannot read `~/.ssh` keys, `~/.aws`,
  `~/.config/gcloud` and other saved logins. Git over HTTPS, `gh` and npm still work; `git`
  over SSH, `aws` and `gcloud` fail as if signed out. To let one through, add its exact path
  to `sandbox.filesystem.allowRead` in the account's own `settings.json`
  (`~/.local/share/squadrn/accounts/claude/<account>/settings.json`), not in
  `~/.claude/settings.json`, which squadrn's sessions do not read. `sqd sync` keeps keys you
  add there.
- **Agent versions.** Each release is tested with a range of Claude Code and Codex versions
  and accepts newer ones up to a ceiling: the next minor release of Claude Code, five minor
  releases ahead for Codex. `sqd version` prints both. With an agent outside the accepted
  range, `sqd sync` stops: update an older agent, or pass `--force` for one at the ceiling
  or past it.
- **Shells.** The `PATH` line is written for bash and zsh, for terminals, tmux and SSH sessions. `ssh host claude` and cron read no such
  file: use `sqd run claude` there. In fish, add the shims folder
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

squadrn is an independent project. It is not affiliated with, endorsed by or sponsored by Anthropic or OpenAI. "Claude" and "Claude Code"
refer to Anthropic's products and "Codex" to OpenAI's.
