# Getting started

This guide takes a machine with Claude Code (or Codex) installed to a first workspace that
runs its own account. It takes about ten minutes, most of it signing in.

You need macOS or Linux, `git`, bash or zsh, and the agents you want to use, installed and
working on their own (`claude --version`, `codex --version`). squadrn does not install agents.

## 1. Install squadrn

```sh
curl -fsSL https://github.com/hoangthaininh/squadrn-cli/releases/latest/download/install.sh | sh
```

This installs `~/.local/bin/squadrn` and a short name, `sqd`, next to it, without `sudo`.
On macOS you can use Homebrew instead: `brew install hoangthaininh/tap/squadrn`. See the
[README](../README.md#install) for what the script checks and its options.

Check it:

```sh
sqd version
```

The second line lists the agent versions this release was tested with.

## 2. Set up the machine

On your first machine, start from a template profile:

```sh
sqd init --template
```

`init` creates squadrn's folders, a profile at `~/.config/squadrn/profile/squadrn.toml` in a
new Git repository with one commit, which it records as trusted, and the shims `claude` and
`codex`. It then offers to add one line to your shell's startup file (`~/.zshrc`, or
`~/.bashrc`; `~/.bash_profile` on macOS):

```sh
export PATH="$HOME/.local/share/squadrn/shims:$PATH"
```

Without a terminal (in a script) and without `--yes`, it prints the line for you to add
instead. Open a new shell afterwards. From then on, typing `claude` or `codex` runs the shim,
which picks the account for the current folder and starts the real agent.

If your team already has a profile, clone it instead:

```sh
sqd init --profile git@github.com:acme/squadrn-profile.git
```

and skip to step 5. Given a new, empty repository, `init --profile` commits the template in
it; push it with the command `init` prints. `init` never replaces a profile that is already
on the machine: to share one you started from the template, add the repository as its remote
and push, as the comments at the top of `squadrn.toml` show:

```sh
git -C "$(sqd profile path)" remote add origin git@github.com:acme/squadrn-profile.git
git -C "$(sqd profile path)" push -u origin HEAD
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

A workspace is a folder tree that uses given accounts:

```sh
sqd workspace add personal --dir ~/code --claude personal-claude
```

squadrn looks for lockfiles (`go.mod`, `pnpm-lock.yaml`, …) in the folder and up to two levels
below, so a folder of several repositories is covered, and writes the matching `toolchains`
into the workspace: the agent may then run their tests and reach their package registries.
Workspaces can nest: a client folder inside `~/code` can have its own
workspace and account.

## 5. Apply the profile

```sh
sqd sync --dry-run
sqd sync
```

`sync` writes the account settings, the workspace settings and the plugin squadrn loads into
every Claude Code session. It shows the plan and asks before it changes anything.

An agent that updated itself to a release newer than the newest tested one is fine up to a
ceiling, which `sqd version` prints. If `sync` stops with "past the tested range", your agent
reached that ceiling: read the release notes, then run `sqd sync --force` (see
[`agent.version_untested`](troubleshooting.md#agentversion_untested)). If it says "older
than", update the agent ([`agent.version_unsupported`](troubleshooting.md#agentversion_unsupported)).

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
(sign-in, settings, plugin). Each problem names a code with an entry in
[troubleshooting](troubleshooting.md) and the command that fixes it.

Then, inside a workspace folder:

```sh
cd ~/code
sqd which claude
```

It prints the workspace, the account and the environment `claude` gets there. Start a
session with `claude` as usual.

## Day to day

- Edit `squadrn.toml` and run `sqd sync` after each change. Commit the profile like any
  other repository; `sqd profile path` prints where it is.
- On other machines, `sqd init --profile <url>` once, then `sqd profile pull` and `sqd sync`
  when the profile changes. `pull` shows every new commit and asks before applying it. If you
  committed on two machines, it says so: run `git -C "$(sqd profile path)" pull --rebase`,
  then `sqd profile pull` again.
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
