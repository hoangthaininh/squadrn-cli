# Getting started

This guide takes a machine with Claude Code (or Codex) installed to a first workspace that
runs its own account, then shares the profile with your other machines. It takes about ten
minutes, most of it signing in.

You need macOS or Linux, `git`, bash or zsh, and the agents you want to use, installed and
working on their own (`claude --version`, `codex --version`). squadrn does not install agents.

## 1. Install squadrn

Install the latest stable release with the script, or with Homebrew on macOS:

```sh
curl -fsSL https://github.com/hoangthaininh/squadrn-cli/releases/latest/download/install.sh | sh
brew install hoangthaininh/tap/squadrn
```

Both work once 0.1.0 is out. Until then squadrn has only pre-releases, and there is no latest
release to download: `curl` fails with a 404, `sh` gets an empty script and exits without an
error, and nothing is installed. The tap has no cask yet either. Pick a pre-release on the
[releases page](https://github.com/hoangthaininh/squadrn-cli/releases); its notes show the
exact command, which has this form:

```sh
curl -fsSL https://github.com/hoangthaininh/squadrn-cli/releases/download/v<version>/install.sh | SQUADRN_VERSION=<version> sh
```

See the [README](../README.md#install) for what the script checks and its options.

The script installs `~/.local/bin/squadrn` and a short name, `sqd`, next to it, without
`sudo`. On a stock macOS, `~/.local/bin` is not on your `PATH`: the script says so and prints
the line to add to your shell's startup file (`~/.zshrc`, or `~/.bashrc`):

```sh
export PATH="$HOME/.local/bin:$PATH"
```

Add it and open a new shell. Its last line, `Next: … init --template`, is step 2; until the
new shell, use the full path it shows, `~/.local/bin/sqd`.

Check the install:

```sh
sqd version
```

The second line lists the agent versions this release was tested with, and the third the
ceiling: newer agents are accepted up to, not including, those versions.

## 2. Set up the machine

On your first machine, start from a template profile:

```sh
sqd init --template
```

`init` creates squadrn's folders; a profile at `~/.config/squadrn/profile/squadrn.toml` in a
new Git repository, with the template committed and that commit recorded as trusted; and
the shims `claude` and `codex`. It then offers to add one line to your shell's startup file
(`~/.zshrc`, or `~/.bashrc`; `~/.bash_profile` on macOS):

```sh
export PATH="$HOME/.local/share/squadrn/shims:$PATH"
```

Without a terminal (in a script) and without `--yes`, it prints the line and the file to add
it to, and changes no file. Open a new shell afterwards. From then on, typing `claude` or
`codex` runs the shim, which picks the account for the current folder and starts the real
agent.

fish is not set up for you: `init` prints the line for `~/.config/fish/config.fish`, which
adds the shims folder:

```text
fish_add_path "$HOME/.local/share/squadrn/shims"
```

`init` ends with the next steps to run, numbered when there are several. If your team
already has a profile, see [another machine](#another-machine) instead.

To complete `sqd` commands and flags with Tab, load the completion script
from your shell's startup file: `source <(sqd completion zsh)` in `~/.zshrc` (after
`compinit`), `source <(sqd completion bash)` in `~/.bashrc`, or once for fish:

```sh
sqd completion fish > ~/.config/fish/completions/sqd.fish
```

## 3. Add an account

Name accounts after who issues and pays for them. For a Claude Max plan of your own:

```sh
sqd account add claude personal-claude --auth subscription --plan max
```

squadrn shows the tables it will append to `squadrn.toml` and asks first. For a new plan it
also appends a tier table that maps `fast`, `balanced` and `deep` to models. The account gets
its own folder under `~/.local/share/squadrn/accounts/claude/`.

Other kinds of accounts:

```sh
sqd account add claude acme-claude --auth subscription --plan team
sqd account add codex acme-codex --auth subscription
sqd account add codex acme-codex-ci --auth api-key --secret pass:openai/acme-ci
```

An API key is never stored: `--secret` is a reference to where it lives (pass, macOS
Keychain, 1Password or an environment variable). See [the profile](profile.md#secret-references).

## 4. Add a workspace

A workspace is a folder tree and the accounts its agents use. Name at least one agent's
account with `--claude` or `--codex`:

```sh
sqd workspace add personal --dir ~/code --claude personal-claude
```

An agent without an account in the workspace may not run there. squadrn looks for lockfiles
(`go.mod`, `pnpm-lock.yaml`, …) in the folder and up to two levels below, so a folder of
several repositories is covered, and writes the matching `toolchains` into the workspace: the
agent may then run their tests and reach their package registries. It also writes the
toolchain's typecheck as a commented `[workspace.<name>.gate]` table; remove the `#` to make
Claude run it before it stops (see [the gate](profile.md#workspacenamegate)).

Workspaces can nest: a client folder inside `~/code` can have its own workspace and account.

## 5. Apply the profile

```sh
sqd sync --dry-run
sqd sync
```

`sync` writes the account settings, the workspace settings and the plugin squadrn loads into
every Claude Code session. It shows the plan and asks before it changes anything; answering
no changes nothing and exits 1. It ends with the next step: `sqd account login <name>` for
each account in use that is not signed in yet, else `sqd doctor`.

Each squadrn release is tested with a range of agent versions and accepts newer ones up to a
ceiling: the next minor release of Claude Code, five minor releases ahead for Codex.
`sqd version` prints both. `sync` stops when an agent is outside the accepted range:

- older than the tested range: update the agent (`claude update`), see
  [`agent.version_unsupported`](troubleshooting.md#agentversion_unsupported);
- at the ceiling or past it: update squadrn, or read its release notes and run
  `sqd sync --force`, see [`agent.version_untested`](troubleshooting.md#agentversion_untested).

## 6. Sign in

```sh
sqd account login personal-claude
```

This runs the agent's own sign-in (`claude auth login` or `codex login`) in the account's
folder. The browser flow is the agent's; squadrn never sees your password or token. Repeat
for each account. Accounts with `auth = "api-key"` on Claude need no sign-in.

## 7. Check

```sh
sqd doctor
```

`doctor` checks the machine (shim first on `PATH`, agent versions) and each workspace
(its folder, sign-in, settings, plugin, gate). Under each problem it prints a code with an
entry in [troubleshooting](troubleshooting.md) and the command that fixes it, and it ends
with those commands, each once:

```text
workspace personal  (~/code)
  fail  claude  personal-claude is not signed in
                auth.signed_out  Run: sqd account login personal-claude

1 failure, 0 warnings
Next: sqd account login personal-claude
```

Then, inside a workspace folder:

```sh
cd ~/code
sqd which claude
```

It prints the workspace, the account and the environment `claude` gets there. Start a
session with `claude` as usual.

## Share the profile

The profile is a Git repository at `sqd profile path`. To use it on other machines, or with
the people who share your accounts, publish it to a repository of your own. Create an empty
private repository on your Git host, then commit what `account add` and `workspace add`
appended and push:

```sh
git -C "$(sqd profile path)" add squadrn.toml
git -C "$(sqd profile path)" commit -m "Add the personal workspace"
git -C "$(sqd profile path)" remote add origin git@github.com:you/squadrn-profile.git
git -C "$(sqd profile path)" push -u origin HEAD
sqd profile pull
```

`init` recorded only the template commit as trusted, so `sqd sync` warns and `sqd doctor`
reports [`profile.not_approved`](troubleshooting.md#profilenot_approved) for commits made in
the folder. With nothing new on the remote, `sqd profile pull` shows those commits with their
diff, asks, and records the last one as trusted. A profile with no remote yet works the same
way: `pull` then only approves the commits made here.

## Another machine

Install squadrn (step 1), then clone the profile:

```sh
sqd init --profile git@github.com:you/squadrn-profile.git
```

`init` clones the repository, checks that it holds only profile files, records the cloned
commit as trusted (with `require_signed`, after checking its signature), and sets up the
shims and the `PATH` line as in step 2. It then prints the next steps: sign in to each
account (`sqd account login <name>`) and `sqd sync`; finish with `sqd doctor`.

- **An empty repository** gets the template: `init` commits it locally, records it as
  trusted, and prints `git -C ~/.config/squadrn/profile push -u origin HEAD` as the first
  next step. Continue from step 3.
- **A profile already on the machine** is never replaced. If it has no remote, `init` stops
  with [`profile.no_remote`](troubleshooting.md#profileno_remote) and prints the commands to
  push it to the URL; if it comes from another URL, with
  [`profile.other_remote`](troubleshooting.md#profileother_remote) and the command that moves
  it aside and clones the URL.

## Day to day

- Edit `squadrn.toml` (or use `account add` and `workspace add`), run `sqd sync`, then
  commit and push the profile as above, followed by `sqd profile pull` to approve your commit.
- When the profile changed elsewhere, run `sqd profile pull`, then `sqd sync`. `pull` shows
  every new commit with its author and diff, and asks before it records the new trusted
  commit.
- If you committed on two machines, `pull` stops with
  [`profile.diverged`](troubleshooting.md#profilediverged): run
  `git -C "$(sqd profile path)" pull --rebase`, then `sqd profile pull` again, which reviews
  both sides, and push.
- A remote whose history no longer holds your trusted commit (a force push) is refused with
  [`profile.history_rewritten`](troubleshooting.md#profilehistory_rewritten).
- `sqd run claude -- -p "…"` runs an agent with the workspace's account from a script.
- `eval "$(sqd env)"` puts the variables the shim would set into the current shell, for
  tools that start the agent themselves. `sqd env --format fish` prints fish syntax.
- To run an agent without squadrn once: `SQUADRN_DISABLE=1 claude`.

## Editors

The Claude Code extension for VS Code (and Cursor, Windsurf, VSCodium) starts its own copy of
Claude Code, not the `claude` on your `PATH`, so it does not go through the shim by default.

```sh
sqd ide vscode install
```

sets the extension's `claudeCode.claudeProcessWrapper` so its sessions start through squadrn
and use the account of the folder you open. This was not yet checked against every editor:
see [Known limits](../README.md#known-limits).

## Remove squadrn

```sh
sqd self uninstall
```

restores every file squadrn changed, takes its line out of your shell startup file and its
setting out of editors, stops background Claude sessions started through its launcher, and
deletes its folders and the binary the install script put in place. Account folders, with
their sign-ins, are kept unless you add `--purge`. The profile and `config.toml` are kept.
Run `sqd self uninstall --dry-run` first to see the plan; with Homebrew, finish with
`brew uninstall squadrn`.
