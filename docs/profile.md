# The profile: `squadrn.toml`

The profile says which account each workspace uses and how the agents behave there. It is
one TOML file, `squadrn.toml`, in a Git repository at `~/.config/squadrn/profile`
(`sqd profile path` prints where). Keep it in Git and share it with the people who use the
same accounts; it holds no secrets and no code.

squadrn changes the profile only in commands you run for that, after showing the lines and asking, and leaves your comments and order
alone. `sqd account add` and `sqd workspace add` append tables to the end, the two `remove` commands take one out, and `sqd account token`
changes the keys of its account. With `--commit` they also commit the change and approve it. To change or remove something by hand,
edit the file, commit it, approve the commit with `sqd profile pull`, then run `sqd sync`.

Agents and hooks never read this file directly. `sqd sync` copies the content you approved
into squadrn's state folder, and the shim, the launcher and every hook (including the gate
command) read only that copy. An edit, or a commit that arrives by a plain `git pull`, takes
effect only once it is approved and synced. See [Approval](#approval).

## Editor support

The template starts with a schema line, at the tag of the release that wrote it (a
pre-release such as `v0.1.0-rc.1` included):

```toml
#:schema https://raw.githubusercontent.com/hoangthaininh/squadrn-cli/v0.1.0/schema/squadrn.schema.json
```

Editors with Taplo or the Even Better TOML extension read it and check keys and values as
you type, including the rules between keys: a Claude account's plan, if set, is one from the list,
`api-key` and `oauth-token` need a `secret` and other sign-ins take none, Claude with `wif` needs plan `api`,
and a tier table needs all three tiers. A build from source names the schema on `main`, which
may hold rules newer than your release. After an upgrade, change the version in the line to
check against the new rules.

## A complete example

```toml
schema = 1

# Name accounts after who issues and pays for them.
[account.acme-claude]              # a Team seat from Acme
agent    = "claude"
plan     = "team"
auth     = "subscription"
identity = "dev@acme.com"          # optional: the email the sign-in must report

[account.personal-claude]          # your own Max plan
agent = "claude"
plan  = "max"
auth  = "subscription"

[account.acme-codex]
agent = "codex"
auth  = "subscription"

[account.acme-codex-ci]
agent  = "codex"
auth   = "api-key"
secret = "pass:openai/acme-ci"     # a reference, never the key

# Name workspaces after the client or project.
[workspace.acme]
dir    = "~/work/acme"
client = "acme"
claude = "acme-claude"             # each agent key allows that agent here
codex  = "acme-codex"
policy = "policies/acme.md"

[workspace.acme.agent]
toolchains = ["pnpm", "go"]
model      = "sonnet"
effort     = "high"
allow      = ["Bash(pnpm db:status *)"]
domains    = ["github.com"]

[workspace.acme.gate]
command = "pnpm -F api typecheck"
timeout = "90s"

[workspace.personal]
dir    = "~/code"
claude = "personal-claude"

[workspace.personal.agent]
toolchains = ["bun"]
tier       = "balanced"

# Nested in ~/code: the most specific folder wins.
[workspace.globex]
dir    = "~/code/globex"
client = "globex"
claude = "personal-claude"

[tier.claude.team]
fast     = "haiku"
balanced = "sonnet"
deep     = "opus"

[tier.claude.max]
fast     = "haiku"
balanced = "sonnet"
deep     = "opus"
```

## Top level

| Key | Value |
| --- | --- |
| `schema` | `1`. A newer number means the profile needs a newer squadrn. |

## `[defaults]`

| Key | Value |
| --- | --- |
| `secret_backend` | Reserved, not used: `pass`, `keychain`, `onepassword` or `env`. Each [secret reference](#secret-references) names its own backend, so leave it out; older profiles that set it stay valid. |

The template has no `[defaults]` table, and squadrn sets no default for this key.

## `[account.<name>]`

An account is one sign-in of one agent. Each gets its own folder under
`~/.local/share/squadrn/accounts/<agent>/<name>`, which the agent uses as `CLAUDE_CONFIG_DIR`
or `CODEX_HOME`, so its sign-in, history and settings stay apart from the others. On one machine, one Claude account can
be [your own `~/.claude`](#your-own-claude-as-an-account) instead.

| Key | Value |
| --- | --- |
| `agent` | `claude` or `codex`. Required. |
| `auth` | `subscription`, `api-key`, `oauth-token` or `wif`. Required. |
| `plan` | Claude: optional, one of `pro`, `max`, `ultra`, `team`, `enterprise` or `api`; `api` is a Claude Console account. Without it, the tiers run `haiku`, `sonnet` and `opus`. Codex: optional free text, for your own notes. |
| `secret` | Required with `auth = "api-key"` or `"oauth-token"` and not allowed otherwise. A [secret reference](#secret-references). |
| `secret_expires` | Optional, only with `auth = "oauth-token"`: the last day of the token, such as `2027-12-31`. `sqd doctor` warns from 30 days before it. |
| `identity` | Optional. The email the agent must report after sign-in; `sqd account login` and `sqd doctor` check it. For a token nothing reports one, so `sqd account token` asks whose it is, and `sqd account list` shows it. |
| `own_setup` | Claude, optional: `true` links your own skills, subagents, commands, output styles, rules and `CLAUDE.md` from `~/.claude` into the account. |
| `own_mcp` | Claude, optional: `true` loads the MCP servers you added with `claude mcp add --scope user`. |

An account starts clean, so that nothing of yours reaches a client's organization. Set the last two only for an
account of your own. `settings.json`, hooks and plugins of `~/.claude` are not shared: set them up in the account.
Add a server before you set `own_mcp`; Claude Code does not start when there never was one. Machines that share the
profile need squadrn 0.8.0 or later for these keys.

How each kind signs in:

| Agent and `auth` | Sign-in |
| --- | --- |
| Claude, `subscription` | `sqd account login <name>` runs `claude auth login` in the account's folder (with `--console` for `plan = "api"`). |
| Claude, `api-key` | No sign-in. `sqd sync` sets `apiKeyHelper` so Claude Code asks squadrn for the key when it needs it. |
| Claude, `oauth-token` | You run `claude setup-token` and store the token yourself. squadrn reads it as `claude` starts. See [below](#a-token-that-lasts-a-year). |
| Claude, `wif` | No sign-in. For CI: the job sets the Workload Identity Federation variables. Only with `plan = "api"`. |
| Codex, `subscription` | `sqd account login <name>` runs `codex login` in the account's folder. |
| Codex, `api-key` | `sqd account login <name>` passes the key to `codex login --with-api-key` on stdin. |
| Codex, `wif` | No sign-in. The job sets `OPENAI_FEDERATION_RULE_ID` and `OPENAI_IDENTITY_TOKEN_FILE`. |

### A token that lasts a year

A `claude auth login` ends after a few weeks. For an account you use only for sessions, a token from
`claude setup-token` lasts one year:

```toml
[account.personal-claude-2]
agent  = "claude"
auth   = "oauth-token"
secret = "pass:claude/personal-2"   # pass:, keychain: or env:, not op://
secret_expires = "2027-12-31"
```

`sqd account token <name>` sets this up for an account you have, and replaces its token a year later:

1. It asks you to run `claude setup-token` in another terminal.
2. `pass` (on macOS the Keychain) asks for the token and keeps it. squadrn does not see it.
3. squadrn asks for its last day and whose it is, shows the change to `squadrn.toml`, makes it, and runs `sqd sync`.
4. It offers to stop the account's background service, which keeps the old sign-in. That ends its background sessions.

Try a session, then sign the old login out with `sqd account logout <name>`. The account keeps its folder, so its history and
settings stay. To go back, set `auth = "subscription"`, delete `secret` and `secret_expires`, and run `sqd sync` and
`sqd account login <name>`.

- **Check whose token it is before you approve it** in the browser. Nothing tells squadrn afterwards, so a token stored under
  the wrong account is not noticed.
- **When it has ended, do not use `/login`,** although Claude Code says so: that helps only the session it runs in. Run
  `sqd account token <name>`. squadrn warns from 30 days before `secret_expires`, and in the status line from 7 days before.
- **No Remote Control and no claude.ai connectors** with such a token. Keep `subscription` for accounts that need them.
- **No token, no session.** When the secret cannot be read, `claude` does not start; it never falls back to another login.
- **`pass` asks for its passphrase** as often as `gpg-agent` forgets it. A background service cannot ask, so its
  sessions fail while the key is locked. `default-cache-ttl` and `max-cache-ttl` in `gpg-agent.conf` set how long it stays open.
- **Outside every workspace** the shim adds no token. Use `sqd run claude --account <name>` there.
- Every machine that shares the profile needs a squadrn that knows these keys.

Names of accounts and workspaces are 2 to 32 lowercase letters, digits and dashes, starting
with a letter.

## `[workspace.<name>]`

A workspace is a folder tree. Inside it, `claude` and `codex` start with the workspace's
accounts and settings.

| Key | Value |
| --- | --- |
| `dir` | Required. An absolute path or one that starts with `~/`. |
| `claude` | The Claude account to use, or a list of them: the pool. Without it, `claude` may not run in this workspace (exit code 5). |
| `codex` | The Codex account to use, or a pool. Without it, `codex` may not run here. |
| `pick` | Optional. `manual` (the default) runs `claude` on the first account of the pool, or the one `sqd use` picked. `least-used` runs it on the account with the most room by the readings in `sqd usage`: by the fuller of its 5-hour and 7-day windows: accounts below 90% first, then accounts nothing is known of, then the rest, never one marked limited; `sqd use <account>` still wins until that account hits its limit or `sqd use --reset`. Claude only, so it needs a `claude` key. squadrn before 0.2.0 refuses the key, so turn it on once every machine has 0.2.0. |
| `client` | Optional free text: who owns the code. |
| `policy` | Optional. A Markdown file directly in the profile repository's `policies/` folder, written `policies/<name>.md`, such as `policies/acme.md`, with the AI agreement for this workspace. Any other form makes the profile invalid. `sqd init` and `sqd profile pull` also check that the commit holds the file; the shim and `sync` check only the form, so a missing file never stops an agent. |

### Account pools

`claude` and `codex` take one account name, or a non-empty list of account names of that
agent, each named once:

```toml
[workspace.personal]
dir    = "~/code"
claude = ["personal-claude", "personal-claude-2"]
```

The first account is the default. `sqd use personal-claude-2` in the workspace's folder picks
another account of the pool on this machine only; it records the pick in `selected.json` in
squadrn's state folder and leaves the profile alone, so nothing needs a commit. A pick counts
while the approved profile still lists the account in the pool; otherwise the default runs
and `sqd doctor` warns with `workspace.selection_stale`. Sessions on any account of the pool
may work in the workspace, so one opened before a switch keeps going.
`sqd sync --workspace <name>` sets up every account of the pool; the workspace's Claude
settings layer takes its tier models from the default account's plan. A single name is a
pool of one, so profiles written before pools keep their meaning.

Workspaces may nest. A folder belongs to the workspace whose `dir` is its longest prefix,
compared by whole path components, so `~/work/acme` and `~/work/acme-old` are different.
Two workspaces may not share a folder.

Inside a Git worktree that lives outside every workspace, squadrn uses the workspace of the
worktree's main repository. A bare repository has no folder of its own to go by, so keep its
worktrees inside the workspace's folder.

## `[workspace.<name>.agent]`

Per-project agent settings. `sqd sync` writes them to
`~/.local/share/squadrn/workspaces/<name>/settings.json`, which the shim passes to Claude
Code with `--settings`. Nothing is written into your repositories.

| Key | Value |
| --- | --- |
| `toolchains` | Presets from `pnpm`, `npm`, `yarn`, `bun`, `go`, `uv`. Each allows a few commands (tests, lint, typecheck) without asking, in the sandbox only, adds its package registry to the sandbox's network list and suggests a gate command. `sqd workspace add` detects them from lockfiles in the folder and up to two levels below, skipping hidden folders, `node_modules`, `vendor` and links to folders. |
| `allow` | Extra Claude Code permission rules, such as `"Bash(pnpm db:status *)"`. Such a rule also answers when the command asks to leave the sandbox, so name only commands whose content Claude cannot change. Rules that allow everything (`Bash`, `Bash(*)`, `Edit(~/**)`, `mcp__server__*`) are refused. |
| `domains` | Extra host names the sandbox may reach, such as `"github.com"` or `"*.example.com"`. No scheme, path or port. |
| `model` | The main session's model: `haiku`, `sonnet`, `opus`, `fable`, `best`, `opusplan`, `default` or a full model name; `[1m]` after `sonnet`, `opus`, `opusplan` or a full name. |
| `tier` | `fast`, `balanced` or `deep`, when `model` is not set: the model comes from the tier table of the account's plan, or the tier's default alias for an account with no plan. For Codex it comes from `[tier.codex]`, which a workspace with a `codex` account and a `tier` needs, and is passed as `-c model="…"`. |
| `effort` | `low`, `medium`, `high` or `xhigh`. |
| `advisor` | A stronger model Claude consults at decision points: `fable`, `opus`, `sonnet` or a full name. Deprecated: Claude Code turns the advisor off from January 5, 2027, and `sqd sync` and `sqd doctor` [warn](troubleshooting.md#workspaceadvisor_deprecated). Use one strong `model` instead. |
| `code_mode` | `true` turns on Claude Code's experimental Code Mode. Its JavaScript runs outside the sandbox; leave it off for client work. |
| `cross_session` | `true` lets sessions of this workspace message, and take messages from, your other sessions on this machine, also those of other workspaces. Claude finds sessions of the same account by name, and those of this workspace on other accounts with `sqd ps --peers`. Off by default. |
| `trust_repos` | `true` lets `claude -p` and scripts load what the repositories of this workspace bring: their settings, `CLAUDE.md`, skills, hooks and MCP servers, which run without asking. Turn it on only where every repository is yours, and clone no strange one there. Off by default ([why](#settings-of-your-own-and-scripts)). squadrn before 0.11.0 refuses the key, so turn it on once every machine has 0.11.0. |
| `safety` | `full` (the default), `basic` or `off`: how many of squadrn's safety rules the workspace has. |

### Settings of your own, and scripts

Every `claude` in a workspace starts with the workspace's rules, also one typed inside a session (ADR 0087):

- **`claude --settings mine.json`** adds your settings to the workspace's. Your value wins and lists are joined, except for the
  sandbox, denied permissions, hooks turned off and the other rules, which stay; a line on the terminal names them. Settings that
  pick who the session runs as, such as `apiKeyHelper`, are [refused](troubleshooting.md#launchsettings_identity).
- **`claude -p`** and scripts load nothing a repository brings, since nobody is asked there whether to trust it: a strange one
  could run its hooks and send your account's token elsewhere. That leaves out its `CLAUDE.md` and skills too. For repositories
  of your own, set `trust_repos = true`, or pass `--setting-sources user,project` for one run.

### Safety levels

| | `full` | `basic` | `off` |
| --- | --- | --- | --- |
| The right account, and no prompt for another workspace's folder | yes | yes | yes |
| Claude cannot print the API keys and tokens squadrn looks after | yes | yes | yes |
| Denied reads of `.env*`, `*.pem` and `*.key`, no force push, and the hook that stops destructive commands | yes | yes | no |
| Denied reads of the sign-in files of your accounts | yes | yes | no |
| `--dangerously-skip-permissions` refused | yes | yes | no |
| Claude Code's sandbox turned on | yes | no | no |
| A command that `toolchains` allows is asked about when it wants to leave the sandbox | yes | no | no |

Use `basic` where the sandbox gets in the way or cannot run, and `off` for a folder where Claude Code should behave as
it does without squadrn. "No" means squadrn does not ask for it: a sandbox you turned on yourself stays on. Your own
settings and the permission mode still decide what Claude may do.

- These are nets against mistakes, not walls: a command that runs outside the sandbox, with your consent or through a rule of your
  own, can do and read what you can.
- Tests that need to leave the sandbox every time, as for Docker, are asked about every time. Leave their tool out of `toolchains`, and
  Claude Code decides as for any other command.
- `sqd profile pull` and `sqd sync` [name each workspace](#approval) that loses rules before you approve the change.
- `sqd workspace show` and `sqd doctor` show the level.
- An account keeps every rule outside your workspaces, also when one of its workspaces has fewer.
- In Codex, `safety` changes the hook only. Its sandbox stays as it is.

Your personal `~/.claude` instructions stay excluded at every level, unless the account has
[`own_setup`](#accountname).

## `[workspace.<name>.gate]`

The gate runs a check, such as a typecheck, each time Claude says it is done. While the check fails, Claude goes back to work with its
output, up to three times for one prompt, and not twice for the same failure.

| Key | Value |
| --- | --- |
| `command` | Optional. A shell command run with `/bin/sh -c` in the session's folder. Without it, the gate runs nothing. |
| `timeout` | Optional. A Go duration such as `"90s"`, above zero and at most `180s`. Default: `[gate].default_timeout` in `config.toml`, `120s` unless set. |
| `sandbox` | Optional. `false` runs the command outside the sandbox described below. Default: `true`. |

When Claude stops with work that did not pass, Claude Code shows a line that says so:

```text
The gate "pnpm typecheck" still fails after Claude went back 3 times. This work is not checked.
```

`sqd ps` shows the same in its column `GATE`: `passed`, `failed`, or `not run` for a check that could not start or took too long. With
`claude -p`, the line is in `--output-format stream-json` only, and the exit code does not tell; ask `sqd ps --all --json`.

**The sandbox.** Claude can write what a check runs: a script in `package.json`, a build file, a test. So on Linux, at `safety = "full"`,
the command runs in a sandbox of its own, made with `bwrap`:

- It can write in the repository, but not in `.git`, `.claude`, `.mcp.json`, `.vscode` and `.idea`. Outside a repository it can write
  in the session's folder, and never in your home folder itself.
- It has no network but a localhost of its own, and does not reach sockets such as Docker's.
- It does not see your SSH keys, cloud sign-ins, `~/.claude`, `~/.codex` and squadrn's accounts.
- It has a cache of its own for each workspace (`XDG_CACHE_HOME`), so the first run can take longer.

A check that needs more, such as the network, a database or Docker, needs `sandbox = false`, and then runs with your full access on every
stop. An approval names such a gate. Without `bwrap` the gate does not run and says so; [install it](getting-started.md), as Claude Code's
own sandbox needs it too. On macOS, and at `safety = "basic"` and `"off"`, the gate runs outside a sandbox. squadrn before 0.11 refuses a
profile with the key.

The gate never picks a command from the repository by itself. `sqd workspace add` writes the suggested command of the first toolchain it
detects as a comment, where the gate has a sandbox; remove the `#` to turn the gate on:

```toml
# [workspace.acme.gate]
# command = "pnpm typecheck"
```

The sandbox keeps a check in; it does not keep it honest. Claude can change a test so that it passes. A command that says all of it, such as
`pnpm exec tsc --noEmit --strict`, is harder to fool than a script with a name. Codex sessions have no gate.

## `[tier.claude.<plan>]` and `[tier.codex]`

Tier tables map `fast`, `balanced` and `deep` to model names. They are the only place model
names appear, so a new model is a one-line change. Every Claude plan an account uses needs its
table, with all three keys; an account with no plan needs none. `sqd account add` appends one
with default models when the plan has none. `[tier.codex]` is optional, unless a workspace with a `codex` account sets
`agent.tier`: then the profile is invalid without it, so the Codex model is never left out
silently. Its values are Codex model names, passed as given.

Values in Claude tier tables are `haiku`, `sonnet`, `opus`, `fable` or a full model name,
without `[1m]`: tiers also choose models for subagents, which do not accept `best` or
`opusplan`.

## Secret references

A `secret` is where the key lives, never the key:

| Backend | Reference |
| --- | --- |
| pass | `pass:openai/acme-ci` |
| macOS Keychain | `keychain:<service>/<account>` |
| 1Password | `op://<vault>/<item>/<field>` (or `op://<vault>/<item>/<section>/<field>`) |
| Environment variable | `env:ACME_OPENAI_KEY` |

`sqd secret check` resolves every reference and reports which work, without printing values.

## What the profile repository may hold

Only `squadrn.toml`, `policies/*.md`, `AGENTS.md` and `README.md`, as regular files without
the executable bit. Anything else (scripts, links, `.gitignore`) makes the profile invalid.
This keeps a pulled profile from running code on your machine.

## Sharing a profile

- `sqd init --template` commits the template and records that commit as trusted. When git
  cannot commit there (no identity, or a signing key it requires), the template stays
  uncommitted and works as it is; commit it before you share it. To share the profile,
  create an empty repository and push to it:
  `git -C "$(sqd profile path)" remote add origin <git-url>`, then
  `git -C "$(sqd profile path)" push -u origin HEAD`.
- `sqd init --profile <git-url>` clones a shared profile on a new machine and records the
  cloned commit as trusted. An empty repository gets the template, committed for you to
  push. `init` never replaces a profile already on the machine; it says how to push it to the
  URL, or how to move it aside and clone the URL instead.
- `sqd profile pull` fetches new commits, checks them, shows every change with its author,
  and applies them only after you agree. A rewritten history, one that no longer holds the
  trusted commit, is refused. When both your clone and the remote have new commits after the
  trusted one, `pull` asks you to `git pull --rebase` first, then reviews the result.
- With `require_signed = true` in `~/.config/squadrn/config.toml`, every new commit must
  carry a signature git can verify.
- `sqd profile status` shows the trusted commit and whether the clone is clean.

## Approval

What a profile commit says runs on every machine that shares it, gate commands included, so
nothing in it takes effect until a person approves it:

- `sqd profile pull` approves new commits, from the remote or made in the folder, after
  showing every one since your last approval with the diff, and records the last one as `trusted_commit`.
- After the diff, `pull` and `sync` say in words what the new profile lets agents do that the last one did not, and `init`
  says it of a profile it clones, before it asks:

  ```text
  This lets agents do more:
    acme  runs "pnpm typecheck" when an agent stops, outside the sandbox
    acme  allows Bash(pnpm db:status *) without asking
  ```
- **Claude asks you first.** When it runs a command that approves something, such as `sqd sync --yes` after an edit of the
  profile, Claude Code shows you its question with that change. Codex cannot ask, so there you run the command yourself. It is a
  net: a script that runs the command is not seen.
- `sqd account add --commit` and `sqd workspace add --commit` commit the table you just
  approved and record that commit as trusted, so you do not approve your own change twice. On
  a terminal they offer the commit when you leave the flag out. With a remote, push afterwards.
- `sqd sync` applies only approved content: it stops with
  [`profile.not_approved`](troubleshooting.md#profilenot_approved) when HEAD is not the trusted
  commit or one before it. When the folder is clean, it reads the content from the commit,
  then records it as the copy agents and hooks run on.
- Uncommitted changes to `squadrn.toml`, `AGENTS.md` or `policies/` depend on the remote. A
  profile kept only on this machine (no remote) needs no commit: `sqd sync` shows the lines
  of `squadrn.toml` and `AGENTS.md`, which becomes the instructions of every Codex account,
  changed since its last sync and asks before it uses the folder as it is; `--yes` approves. A profile shared through a remote stops with
  [`profile.uncommitted`](troubleshooting.md#profileuncommitted) until the change is committed
  and approved, so nothing a teammate has not reviewed reaches agents.
- A profile folder that is not a Git repository, or one with no commit yet, has no trusted
  commit and works like a profile kept only on this machine.
- `sqd doctor` warns about uncommitted changes of a shared profile, and about approved content
  not synced yet ([`profile.not_synced`](troubleshooting.md#profilenot_synced)).

## Machine settings: `config.toml`

`~/.config/squadrn/config.toml` belongs to this machine, not to the profile:

```toml
profile_dir    = "~/.config/squadrn/profile"
trusted_commit = "<the last profile commit you accepted>"
require_signed = false
usage_warn     = 85         # the status line marks a rate-limit window from this percent

[gate]
default_timeout = "120s"    # at most 180s

[adopt]
claude = "personal"         # written by sqd account adopt
```

`usage_warn` is a whole number from 1 to 100; `sqd statusline` marks a 5-hour or 7-day window
with `⚠` once that much of it is used.

Any other key is an error that names the key and its line, so a typo such as
`require_sign = true` stops squadrn instead of leaving signature checks off. `[ui].color` and
`[log].level`, which earlier versions accepted without reading, are such keys now: delete
them, and use `--color` or `NO_COLOR` for color. With
`require_signed = true`, `sqd init --profile <url>` also checks the signature of the commit it
pins. `sqd sync` stops, and `sqd doctor` warns, when the profile folder's HEAD is not
`trusted_commit` or a commit before it; `sqd profile pull` reviews those commits and pins HEAD.

### Your own `~/.claude` as an account

`sqd account adopt <name>` lets a Claude account with a subscription use the Claude Code you already have: its sign-in,
history, plugins and MCP servers. squadrn writes nothing in `~/.claude`. Each workspace gives its settings as `claude`
starts, and `claude` outside your workspaces works as before.

- It is noted here, not in the profile, so on another machine the account still has a folder of its own.
- Your own `CLAUDE.md`, skills and hooks then apply in every workspace with that account. Do not use it for a client's.
- `sqd account logout` asks first, as it signs Claude Code out on the whole machine. `sqd account purge`, `remove` and
  `token` refuse, and `sqd self uninstall` leaves the folder.
- Start `claude` through squadrn. An editor that runs the real `claude` by its path gets none of the workspace's
  settings; for VS Code and its relatives, run `sqd ide vscode install`.
- `sqd account adopt <name> --undo` gives the account a folder of its own again, with a sign-in of its own.

It needs a claude.ai sign-in in `~/.claude`, and is not there on macOS yet. An older squadrn on the same machine refuses
a `config.toml` with `[adopt]`: undo first if you go back to one.
