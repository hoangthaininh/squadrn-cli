# Getting started

This guide takes a machine with Claude Code (or Codex) installed to a first workspace that
runs its own account, then shares the profile with your other machines. It takes about ten
minutes, most of it signing in.

You need macOS or Linux, `git`, bash or zsh, and the agents you want to use, installed and
working on their own (`claude --version`, `codex --version`). squadrn does not install agents.

## 1. Install squadrn

Install the stable channel with the script, or with Homebrew on macOS:

```sh
curl -fsSL https://github.com/hoangthaininh/squadrn-cli/releases/latest/download/install.sh | sh
brew install hoangthaininh/tap/squadrn
```

Stable is a release about a week old without a known regression. For every release as it
ships, add `-s latest` after `sh`, or install the cask `hoangthaininh/tap/squadrn@latest`.
To update later, run the same command again: `sqd version` prints it for each channel.
A pre-release is in neither channel. Pick one on the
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

Add it and open a new shell. Its last line, `Next: … init`, is step 2; until the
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
new Git repository, with the template committed and that commit recorded as trusted (left
uncommitted when git cannot commit there, which a profile kept on this machine does not
need); and
the shims `claude` and `codex`. It then offers to add one line to your shell's startup file
(`~/.zshrc`; for bash `~/.bashrc` and the login file that tmux and SSH sessions read, such as `~/.profile`; on macOS the login file only):

```sh
export PATH="$HOME/.local/share/squadrn/shims:$PATH"
```

Without a terminal (in a script) and without `--yes`, it prints the line and the file to add
it to, and changes no file. Open a new shell afterwards. From then on, typing `claude` or
`codex` runs the shim, which picks the account for the current folder and starts the real
agent. A command that no shell startup file is read for, such as `ssh host claude` or a cron job, does not find the shim: use
`sqd run claude` there. If you also use another shell than the one in `SHELL`, run `SHELL=/bin/bash sqd init` for it.

fish is not set up for you: `init` prints the line for `~/.config/fish/config.fish`, which
adds the shims folder:

```text
fish_add_path "$HOME/.local/share/squadrn/shims"
```

On a terminal, `init` then guides you to a first session, one question at a time, Enter
taking the default: add an account for Claude Code, or for Codex when only that is installed,
use the current folder as a workspace, apply the profile with `sqd sync`, and sign in. Each answer runs the command this
guide describes below, and answering no stops with the commands left to run. With `--yes`
or in a script, `init` asks nothing and ends with the next steps. If your team already has a
profile, see [another machine](#another-machine) instead.

You can install the agents before or after squadrn. With none installed, `init` sets up the rest and says
where to get one; run `sqd init` again afterwards. `sqd agent list` shows the agents squadrn finds.

`init` also offers a line for Tab completion in zsh and bash. Once a new shell is open, Tab
completes commands, flags, account and workspace names, each with a short description, so
you do not need to remember them: `sqd account show <Tab>` lists your accounts. zsh needs
`compinit` before the line, as Oh My Zsh and most setups run; bash needs the
bash-completion package. For fish, `init` prints the command to run once:

```sh
sqd completion fish > ~/.config/fish/completions/sqd.fish
```

On a machine set up before this, run `sqd init` again: it adds only the missing line, and
`sqd doctor` reminds you while it is missing.

## 3. Add an account

Name accounts after who issues and pays for them. For your own Claude subscription:

```sh
sqd account add claude personal-claude
```

squadrn shows the table it will append to `squadrn.toml` and asks first. The account gets
its own folder under `~/.local/share/squadrn/accounts/claude/`. `--auth` defaults to
`subscription`.

**An account starts clean:** your skills, subagents, commands, `CLAUDE.md` and MCP servers in `~/.claude` are not
there, so that nothing personal reaches a client. For an account of your own, add `--own-setup`, or set the keys
[`own_setup` and `own_mcp`](profile.md#accountname) later and run `sqd sync`.

**You already use Claude Code?** On Linux, `sqd init` offers to use it as your account, with its sign-in, history and
plugins, so there is nothing to sign in to. Later, `sqd account adopt personal-claude` does the same and `--undo` takes it
back. squadrn writes nothing in `~/.claude` ([details](profile.md#your-own-claude-as-an-account)).

You need not know the plan: without `--plan`, the tiers `fast`, `balanced` and `deep` run
Haiku, Sonnet and Opus. Give `--plan` to choose other models per plan: squadrn then appends
a tier table for the plan, which you edit.

Agents and hooks run only on profile content someone approved. While the profile is only on
this machine (no Git remote), that is [`sqd sync`](#5-apply-the-profile): it shows what changed
and asks, and until then the new account is not in use. No commit is needed; `--commit` makes
one all the same. A profile shared through a remote needs the commit, so there the command asks,
and `--commit` answers yes.

Other kinds of accounts:

```sh
sqd account add claude acme-claude --plan team
sqd account add codex acme-codex
sqd account add codex acme-codex-ci --auth api-key --secret pass:openai/acme-ci
```

squadrn does not store an API key: `--secret` is a reference to where it lives (pass, macOS
Keychain, 1Password or an environment variable). See [the profile](profile.md#secret-references).

## 4. Add a workspace

A workspace is a folder tree and the accounts its agents use. From the folder itself:

```sh
cd ~/code
sqd workspace add personal
```

`--dir` defaults to the current folder. Without `--claude` or `--codex`, squadrn takes the first agent
your profile has an account for, one installed here first, and uses its account when there is only one.
Otherwise it asks; in a script, name the account with the flag.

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
every Claude Code session, and records the approved profile the shim and the hooks read. It
shows the plan and asks before it changes anything; answering no changes nothing and exits 1.
If you edited `squadrn.toml` by hand, sync shows the change and asks before it applies it,
for a profile kept on this machine: no commit needed. A profile shared through a remote stops
with [`profile.uncommitted`](troubleshooting.md#profileuncommitted) instead: commit it as the
error says, approve it with `sqd profile pull`, then sync again. It ends with the next step: `sqd account login <name>`
for each account in use that is not signed in yet, else `sqd doctor`.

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
folder. The browser flow is the agent's; squadrn sees neither your password nor the sign-in it leaves. Repeat
for each account. Accounts with `auth = "api-key"` on Claude need no sign-in, and neither do those with
[a token that lasts a year](profile.md#a-token-that-lasts-a-year).

`sqd account list` shows whose each account is, and `--status` how it is signed in, with its plan and the day the login
ends; `sqd account show personal-claude` adds the organization. Claude Code does not say whose a token is, so
`sqd account token` asks; for a token you have already, `sqd account token <name> --identity <email>` says it.

**A Codex account needs one more step.** squadrn adds a hook that stops destructive commands, such as a
force push, and Codex skips a hook until you have reviewed it. In the workspace's folder, start `codex`,
run `/hooks`, and trust the ones that run `squadrn`. Codex asks again only when a new squadrn changes them;
`sqd doctor` shows accounts that still wait.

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
private repository on your Git host. Commit what is not committed yet and approve it, then push:

```sh
git -C "$(sqd profile path)" commit -am "Add my accounts and workspaces"
sqd profile pull
git -C "$(sqd profile path)" remote add origin git@github.com:you/squadrn-profile.git
git -C "$(sqd profile path)" push -u origin HEAD
```

Commits you make by hand in the folder are not approved yet: `sqd sync` stops and `sqd doctor`
reports [`profile.not_approved`](troubleshooting.md#profilenot_approved). With nothing new on
the remote, `sqd profile pull` shows those commits with their diff, asks, records the last
one as trusted, and goes on to `sqd sync`. A profile with no remote yet works the same way: `pull`
then only looks at the commits made here.

## Another machine

Install squadrn (step 1), then clone the profile:

```sh
sqd init --profile git@github.com:you/squadrn-profile.git
```

`init` clones the repository, checks that it holds only profile files, says what the profile lets
agents do, such as the commands it runs when Claude stops, and asks whether to use it. After a yes it records the cloned
commit as trusted (with `require_signed`, after checking its signature), and sets up the
shims and the `PATH` line as in step 2. It then prints the next steps: sign in to each
account (`sqd account login <name>`) and `sqd sync`; finish with `sqd doctor`. `init` also
records the cloned commit as the approved profile agents run on, so sign-in works before the
first sync.

- **An empty repository** gets the template: `init` commits it locally, records it as
  trusted, and prints `git -C ~/.config/squadrn/profile push -u origin HEAD` as the first
  next step. Continue from step 3.
- **A profile already on the machine** is never replaced. If it has no remote, `init` stops
  with [`profile.no_remote`](troubleshooting.md#profileno_remote) and prints the commands to
  push it to the URL; if it comes from another URL, with
  [`profile.other_remote`](troubleshooting.md#profileother_remote) and the command that moves
  it aside and clones the URL.

## Day to day

- A profile kept on this machine: change it with `account add`, `workspace add` or by hand, then run
  `sqd sync`, which shows the change and asks.
- A shared profile: use `account add` and `workspace add` with `--commit`, then `sqd sync`, and
  push. For an edit by hand: commit it, then run `sqd profile pull` to approve your commit and
  sync.
- Until `sqd sync`, agents and hooks keep the profile you approved last.
- When the profile changed elsewhere, run `sqd profile pull`. It shows every new commit with its
  author and diff, asks before it records the new trusted commit, then goes on to `sqd sync`,
  which shows its plan and asks too. In a script, `--yes` only approves; `--yes --sync` does
  both. A plain `git pull` in the profile folder changes nothing agents do: `sqd sync`
  refuses the new commits until `sqd profile pull` approves them.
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
- See usage: the status line of a Claude session shows how much of the account's 5-hour and
  7-day limits is used, and `sqd usage` lists the last reading of every account. Readings
  come from each account's own sessions, so one not used for a while shows an old figure or
  none; Codex accounts have none.

## Switch accounts

A workspace may list several accounts of an agent, a pool, when one subscription runs out of
usage before the day does:

```toml
[workspace.acme]
dir    = "~/work/acme"
claude = ["acme-claude", "acme-claude-2"]   # the first is the default
```

Run `sqd sync`, which shows the edit, asks and sets up every account of the pool, then sign in the
new one (`sqd account login acme-claude-2`). For a profile shared through a remote, commit the
edit and approve it with `sqd profile pull` first. Then, in the workspace's
folder:

```sh
sqd use                    # list the pools, the account in use and the default
sqd use acme-claude-2      # use acme-claude-2 here from now on, on this machine only
sqd use --next             # use the account of the pool with the most room
sqd use --reset            # back to the default
```

`sqd use` shows each account's last 5-hour and 7-day use, as `sqd usage` does. Once the
account in use reaches `usage_warn`, the Claude Code status line suggests the account of the
pool with the most room, when one is known to be below 90%, such as
`→ sqd use acme-claude-2 --continue (12%)`. Room is measured by the fuller of the two windows,
here and wherever squadrn names an account.
`sqd use` changes no file of the profile; other machines keep their own pick. Sessions
already open keep the account they started with, and may keep working in the workspace.

To let squadrn pick for you, add `pick = "least-used"` to the workspace in the profile:
each new `claude` then starts on the account of the pool with the most room, by the same
readings. `sqd which claude` says which account it picked and why. An account you pick with
`sqd use` still wins, until it hits its limit or you run `sqd use --reset`.

When a turn stops because the account hit its limit, your terminal shows a desktop
notification that names the account to switch to, such as
`acme-claude hit its 5-hour limit until 14:30 · sqd use acme-claude-2 --continue`.
iTerm2, WezTerm, Windows Terminal, Ghostty, Warp and Kitty show it as a notification;
other terminals ring the bell. Inside tmux, turn on `allow-passthrough` first (Claude Code
docs, Hooks, "Get terminal notifications inside tmux or GNU screen"). The account stays
marked `limited until 14:30` in `sqd use`, `sqd usage` and the status line until the window
resets or the account answers again. The session itself keeps its account: exit it, then
run the command. When the server is busy and your account has room, the
notification says so, and the account is not marked. An account Claude Code refuses, for one because its plan ended, shows as
`refused: plan ended or no seat`, and squadrn offers another one until it works again.

When several sessions ran in this folder, add `--pick` to choose which
one to resume; the list shows each session's time and size, never what it holds.

With several sessions open in tabs, `sqd ps` lists them with what each one is doing:

```text
WORKSPACE  ACCOUNT       FOLDER          STATE                                         SINCE
acme       acme-claude   ~/work/acme/api working                                       2 minutes ago
acme       acme-claude-2 ~/work/acme/web waiting                                       just now
home       home-claude   ~/code/app      limited, run: sqd use home-claude-2 --continue 1 hour ago
```

`waiting` means a permission prompt or a question waits for you; Claude Code reports it
after about six seconds without typing in that session. A session that shows no sign of
life for six hours is `stale`: it probably closed without saying so. `sqd ps --all` adds
sessions that ended in the last day. In a workspace with [a gate](profile.md#workspacenamegate), a column `GATE` says whether the work
Claude stopped with passed it, and `watch -n 2 sqd ps` keeps the list on screen.
squadrn records only the state, the folder, the account, the session's name and where to message it, never what you typed.

Codex sessions show too, from their first prompt, once you have [reviewed squadrn's hooks](#6-sign-in) for the
account. Codex does not tell squadrn when it stops on a limit, so they are never `limited`.

To carry on the conversation you were having, add `--continue`:

```sh
sqd use acme-claude-2 --continue
```

It switches, then starts `claude --resume <transcript> --fork-session` on the new account with
the newest transcript of this folder from the account used before (with `pick = "least-used"`,
from any account of the pool). The conversation goes on as
a copy with a new session id in the new account's folder, so `/resume` and `claude --continue`
there find it; the original stays with the old account. The copy shares its history, including
files Claude read, with the new account's organization. When `--continue`
finds no transcript, it says so and the switch stays; `claude --resume` then lists the new
account's sessions. Codex cannot resume a
session of another account yet, so `--continue` is Claude only. As a fallback in any case,
run `/squadrn-core:handoff` in the old session before you switch: it writes `HANDOFF.md`
for the next session to read.

## Several sessions at once

Start with the simplest way, and add a session only for work that is worth one:

| Work | Way |
| --- | --- |
| A request | One session: `claude`. It gives parts to subagents of its own. |
| A finished change that is large, or touches sign-in, money or data | `/code-review` in that session: a reader with fresh eyes, built into Claude Code. |
| Work that stands by itself, in other files and with its own way to tell it is done | One more session, such as `sqd start payments-api`. |

More agents are not better by themselves. In [a test squadrn keeps](../scripts/ways-of-working/README.md), a lead with an
architect, two engineers and QA cost three to four times one session and took as much longer, for the same result. Split by
what can be worked on apart, not by job title: each handoff between an engineer and a tester loses what the first one knew.

```sh
sqd start payments-api
```

It opens Claude Code under that name, in a Git worktree of its own (`.claude/worktrees/payments-api`), and asks for
the account when the workspace has several, showing how much of each is used; Enter takes one that has room and no open
session. `sqd start` alone asks for the name too. Name it after the work, like a branch.

- The worktree starts from the default branch of your remote, so push or commit there first what the session needs; the
  setting [`worktree.baseRef`](https://code.claude.com/docs/en/worktrees.md#choose-the-base-branch) changes that.
  `--no-worktree` works in the current folder.
- The same name again opens the same worktree. Put `.claude/worktrees/` in your `.gitignore`.
- The first time an account works in a repository, run `sqd run claude --account <name>` there once and answer whether you
  trust it. Until then Claude Code refuses the worktree.

### Giving work to a session

A session knows only what you write, so write what a colleague would have to ask:

```text
Goal: POST /payments accepts a currency; GET /payments shows it.
Files: internal/payments and its tests.
Do not: change the database schema, touch internal/auth, add a dependency, push.
Done when: go test ./internal/payments passes, with a test for an unknown currency.
```

What not to do is the line that saves the most: it keeps a session from being helpful in the wrong place.

### Sessions that talk to each other

Claude Code lets [your sessions message each other](https://code.claude.com/docs/en/cross-session-messaging.md), and
squadrn turns it off until a workspace asks for it: a message can carry work from one workspace into a session of
another. To turn it on, add this to the profile and run `sqd sync`:

```toml
[workspace.acme.agent]
cross_session = true
```

Then tell one session "ask payments-api which currencies it takes". Claude finds the session with `sqd ps --peers`, also on
another account of the workspace's pool, and you can run it too:

```text
NAME          ACCOUNT        FOLDER                                      STATE  ADDRESS
payments-api  acme-claude-2  ~/work/acme/.claude/worktrees/payments-api  idle   uds:/run/user/1000/cc-socks/1240905.sock
```

Each session still asks for permission in its own terminal, and each message counts toward the usage of the account that
reads it. A session open since before the sync has to be opened again.

## Remove an account or a workspace

```sh
sqd workspace remove acme        # show the lines it takes out of squadrn.toml, and ask
sqd account remove acme-claude   # once no workspace uses the account
sqd sync                         # clean up what squadrn wrote for them
sqd account purge acme-claude    # delete the account's folder, with its sign-in and sessions
```

The first two change the profile only, and every other line of it stays as you wrote it. Your
project folders are never touched. `--dry-run` shows the lines and stops.

## Editors

The Claude Code extension for VS Code (and Cursor, Windsurf, VSCodium) starts its own copy of
Claude Code, not the `claude` on your `PATH`, so it does not go through the shim by default.

```sh
sqd ide vscode install
```

sets the extension's `claudeCode.claudeProcessWrapper` so its sessions start through squadrn
and use the account of the folder you open. With a process wrapper set, Claude in the chat
panel cannot see your terminal commands or open tabs, and a conversation can start in another
permission mode (Claude Code docs, VS Code settings, "Run your own Claude Code binary"). This
was not yet checked against every editor: see [Known limits](../README.md#known-limits).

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
