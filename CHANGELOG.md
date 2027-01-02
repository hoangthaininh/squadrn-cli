# Changelog

Every release has a section here, newest first, written before the release is tagged. The
release page on GitHub (<https://github.com/hoangthaininh/squadrn-cli/releases>) adds what
the release workflow generates:

- the Claude Code and Codex versions the release was tested with, and the ceiling for each. A
  newer version below the ceiling is accepted without a warning. With an older version than
  the tested range, or one at the ceiling or past it, `sqd sync` stops until you pass
  `--force`, and `sqd doctor` warns;
- the sections of the official agent docs squadrn relies on that changed since the previous
  release;
- every commit since the previous release, grouped by kind.

Tags with a pre-release part, such as `v0.1.0-rc.1`, are pre-releases for testing. GitHub
does not mark them as the latest release, so neither release channel gets them: `latest`
(the cask `squadrn@latest`, `install.sh` with `sh -s latest`) gets every other release at
once, and `stable` (the cask `squadrn`, `install.sh` by default) a week later. To try one, set `SQUADRN_VERSION`, as its notes show.

Releases follow [semantic versioning](https://semver.org). Before 1.0, a minor version may
change commands, flags, output or file formats; its notes list each such change under
breaking changes.

## [Unreleased]

## [0.11.0] - 2027-01-02

### Added

- `sqd account token` asks whose the token is and keeps the answer as the `identity` of the account, for `sqd account list`.
  `--identity <email>` says it for a token you have already, without touching the token (ADR 0085).
- `trust_repos = true` in `[workspace.<name>.agent]` lets `claude -p` and scripts load the `CLAUDE.md`, settings, skills, hooks and
  MCP servers of the repositories in that workspace. squadrn before this version refuses the key (ADR 0087).

- `sqd ps` has a column `GATE`, and `gate` with `--json`: whether the work Claude stopped with passed the gate of its workspace (ADR 0090).

### Changed

- **Breaking:** on Linux, at `safety = "full"`, the gate's command runs in a sandbox with `bwrap`, because Claude can write what it runs. It
  has no network, no keys, and writes only in the repository. A check that needs more needs `sandbox = false` in
  `[workspace.<name>.gate]`, a key squadrn before this version refuses. Without `bwrap` the gate does not run (ADR 0090).
- The gate checks again each time Claude stops: Claude goes back up to three times for one prompt instead of once, and not twice for the same
  failure. When the work still fails, or the check could not run, a line in the session says so (ADR 0090).
- **Breaking:** `claude -p` on a terminal no longer loads what a repository brings, its `CLAUDE.md` and hooks included, as was
  the case in scripts. A repository you never trusted could run its hooks there and send your account's token elsewhere. Set
  `trust_repos` for workspaces with repositories of your own, or pass `--setting-sources user,project` (ADR 0087).
- **Breaking:** an account that signs in with a subscription or a token no longer takes `ANTHROPIC_BASE_URL` and
  `ANTHROPIC_CUSTOM_HEADERS` from the shell. Put a gateway in the `env` of the account's own `settings.json` (ADR 0087).
- The shims `claude` and `codex` are small scripts instead of links. When squadrn was removed or moved, they stop and say so; the links let the
  shell run the next `claude` on `PATH`, on another account. `sqd sync` replaces them. After a later downgrade, remove the two files and run
  `sqd sync` (ADR 0091).
- An account Claude Code refuses, because its plan ended, you have no seat, a payment is due or the sign-in was revoked, shows as `refused` in
  `sqd use`, `sqd usage` and `sqd start`, and is not offered or picked until it works again. `sqd doctor` warns with `auth.refused` or
  `auth.sign_in_refused`, and `--json` has `refused` (ADR 0086).
- `sqd start` shows how much of each account is used before it asks for one. Enter takes the account in use only while it
  has room; otherwise it takes the least used account without an open session. Before, it offered one at its limit too.
- `sqd profile pull`, `sqd sync` and `sqd init --profile` say in words what a profile lets agents do that the approved one did not:
  a gate command, allow rules, domains, another account, fewer safety rules. This takes the place of the warnings about `safety`. With
  `--json` it is the list `grants` (ADR 0089).
- `sqd init --profile <url>` asks on a terminal before it uses the profile it cloned. With `--yes`, or in a script, it only says what
  the profile lets agents do (ADR 0089).
- When Claude runs a command that approves a change of your profile, such as `sqd sync --yes` after an edit, Claude Code asks you, with
  the change in the question. In Codex the command is blocked, for you to run (ADR 0089).
- In the setup `sqd init` guides you through on a new profile, Enter now also applies the plan at the end, as at every
  other question.

### Fixed

- `claude --settings mine.json` in a workspace adds your settings to the workspace's. They took its place, and its rules were
  gone without a word. Settings that pick who the session runs as are refused (ADR 0087).
- A `claude` started inside a session gets the workspace's rules, and the guard and the gate also after upgrades (ADR 0087).
- bash users got `claude` without squadrn in tmux and over SSH, where a login file such as Ubuntu's `~/.profile` puts `~/.local/bin` first.
  `sqd init` now adds its line there too, and `sqd doctor` warns with `shim.login_shell` until then: run `sqd init` once (ADR 0091).
- On macOS with bash, `sqd init` no longer makes a `~/.bash_profile` that keeps bash from reading your `~/.profile` (ADR 0091).
- A busy server no longer marks an account limited, or makes squadrn suggest another one, while the account has room (ADR 0086).
- `sqd profile pull` shows, and checks the signature of, every commit since your last approval. After a force push and a reset it could
  skip some and approve them unseen (ADR 0089).
- A command that `toolchains` allows, such as `npm test`, no longer runs outside the sandbox without a question at `safety = "full"`.
  Claude can edit what it runs. In the sandbox it still runs without asking (ADR 0088).
- Sessions can no longer read the sign-in files of your other accounts, with the `Read` tool or in the sandbox, unless `safety` is
  `off` (ADR 0088).
- `sqd account list`, `account show` and `sqd doctor` in a session no longer call an account signed out because the sandbox hides its
  sign-in. They say that it cannot be checked from there (ADR 0088).
- `CLAUDE_CODE_USE_ANTHROPIC_AWS`, `CLAUDE_CODE_USE_MANTLE` and `CLAUDE_CODE_USE_ANTHROPIC_GOOGLE_CLOUD` in the shell no longer
  move a session to another provider than its account (ADR 0087).
- `sqd init` and `sqd` name `sqd sync` as the next step while the machine still needs it, as after a "no" to the plan.
  They named `sqd doctor` or `claude`, which then failed.
- `sqd ps` shows a session as `idle` once you stop Claude with Esc. It stayed `working`. Needs Claude Code 2.1.335 or later.

## [0.10.0] - 2027-01-01

### Added

- `sqd start <name>` opens a Claude Code session under a name that says what it works on, in a Git worktree of its own. It
  asks for the name when it is missing, and for the account when the workspace has several; Enter takes one without an open
  session. The getting started guide says when a second session is worth it, and when one is better (ADR 0083).
- `sqd ps --peers` lists the sessions Claude can message from this folder, on every account of the workspace, by name and
  address. In a workspace with `cross_session = true` Claude is told about it and may run it without asking, so you can
  say "give the API to backend" whichever account the session `backend` is on. Claude Code itself lists only the sessions
  of one account. Run `sqd sync` after updating, and open the sessions again (ADR 0082).
- `sqd ps` shows the name of a session set with `--name` or `/rename`; `--json` has `name` and `address`.

### Changed

- `sqd account list` shows the email of each account, also with `--status`, and no longer its folder, which is in
  `sqd account show` and in `--json` as `config_dir`. Claude Code does not say whose a token is, so for
  such an account it is the `identity` of the profile. `--json` has `identity`, and with `--status` also `email` and
  `organization` (ADR 0084).

## [0.9.0] - 2026-12-31

### Added

- `auth = "oauth-token"`: a Claude account can sign in with a token from `claude setup-token`, which lasts a year, kept in
  `pass`, the macOS Keychain or an environment variable. squadrn reads it as `claude` starts and gives it to nothing
  else. `secret_expires` notes its last day: `sqd doctor`, `sqd sync` and `sqd use` warn 30 days before it, and the
  status line in the last week. Such an account has no Remote Control and no claude.ai connectors. An older squadrn
  refuses a profile with these keys (ADR 0078).
- `sqd account token <name>` moves an account you have to such a token, and replaces the token a year later: it has you run
  `claude setup-token`, lets `pass` or the Keychain take the token, changes the profile and runs sync. Something
  that cannot be a token, such as a password typed by mistake, stops it (ADR 0078).
- `safety = "basic"` or `"off"` in `[workspace.<name>.agent]` gives a workspace fewer of squadrn's safety rules: `basic`
  does not turn Claude Code's sandbox on, and `off` also drops the deny rules, the ban on
  `--dangerously-skip-permissions` and all of `guard-bash` but the rule that keeps squadrn's own secrets. Without the key nothing changes. `sqd profile pull` and `sqd sync` name each workspace
  that loses rules, and `sqd workspace show` and `sqd doctor` show the level. An older squadrn refuses a profile
  with this key (ADR 0080).
- `sqd account adopt <name>` lets an account use the Claude Code you already have in `~/.claude`, with its sign-in, history,
  plugins and MCP servers; `--undo` gives it a folder of its own again. squadrn writes nothing in `~/.claude`. `sqd init`
  offers it when it finds a claude.ai sign-in there, so installing squadrn after Claude Code no longer means signing in
  again; `sqd init --yes` never does it. Not on macOS yet. An older squadrn refuses a `config.toml` with
  `[adopt]` (ADR 0079).
- `sqd init --profile <url>` names each workspace of the cloned profile that has fewer safety rules (ADR 0080).
- `sqd doctor` warns when the folder of an `oauth-token` account also holds a claude.ai login (`auth.stored_login`, ADR 0078).
- `sqd agent list` shows the coding agents on this machine, with their version, accounts and state, and those your profile
  needs but this machine lacks. `--all` adds the others squadrn knows; `--json` always has every one (ADR 0081).
- The first time you start an agent your profile has no account for, squadrn's command says once that it runs without
  squadrn, and how to add an account (ADR 0081).

### Changed

- **Breaking:** `claude` or `codex` exits 127 instead of 4 when that agent is not installed and your profile has no account
  for it, or with `SQUADRN_DISABLE=1`: what a shell gives for a command that is not there. The new code is
  `agent.not_installed`. An agent your profile uses still gives 4 (ADR 0081).
- `sqd init` talks only about agents you have or your profile needs. It no longer warns about the others, sets up a Codex
  account when only Codex is installed, and says what to install when there is no agent yet. `sqd` alone names an agent
  that is installed as the next command (ADR 0081).
- `sqd workspace add <name>` without `--claude` or `--codex` also works with Codex: it takes the only account of the first
  agent your profile has one for, an installed agent first. Before, it looked only for a Claude account (ADR 0081).
- The `Run:` line for a missing program says `xdg-open` on Linux, where `open` often does not exist.

### Fixed

- Background sessions (`claude --bg`) of two workspaces that share a Claude account: those of the second workspace took
  the name of the first, and every prompt in them was refused. Run `sqd sync` once after updating.
- A broken `config.toml` stops `sqd` also when `SQUADRN_PROFILE_DIR` is set.

## [0.8.0] - 2026-12-25

### Added

- `sqd profile pull --sync` approves new profile commits and applies them; with `--yes`, one command brings a
  machine up to date from a script (ADR 0070).

- `guard-bash` stops destructive commands in Codex sessions too. sync adds it to each Codex account's `hooks.json`,
  next to your own hooks. **Codex skips a new hook until you review it:** start codex and run `/hooks` once
  for each account; `sqd doctor` shows which ones wait (ADR 0072).
- `sqd ps` lists Codex sessions too: working, waiting for an approval, idle or ended. The hooks it needs are
  reviewed together with `guard-bash` (ADR 0073).
- `own_setup = true` in a Claude account brings your own skills, subagents, commands, rules and `CLAUDE.md` from
  `~/.claude` into it, and `own_mcp = true` your MCP servers. Without them an account still starts clean, which
  `sqd account add` now says. An older squadrn refuses a profile with these keys (ADR 0076).

### Changed

- On a terminal, `sqd profile pull` goes on to `sqd sync` once you approve the new commits: it shows the plan
  and asks before it changes a file. `--yes` alone still only approves (ADR 0070).
- `guard-bash` no longer stops `cat .env.example`, `cp .env.example .env` or deleting your own remote branch. It now
  stops `rm -rf .git`, `rm -rf ..`, reading a private SSH key or a saved sign-in, and `terraform destroy` and
  its like, also as `npx cdk destroy` or `terragrunt run-all destroy` (ADR 0075).

### Fixed

- On Linux, `sqd doctor` said all was well although the system refused Claude Code's sandbox and every shell
  command of Claude failed, as on Ubuntu 26.04. doctor and init now try the sandbox and say how to fix it
  (ADR 0074).
- Once Codex had written into an account's `config.toml`, as it does when you trust a folder, `sqd sync` no longer
  updated that file, so a new model in `[tier.codex]` never reached Codex. sync now changes only its own
  keys there and leaves the rest as it is (ADR 0071).
- `sqd sync` writes an account's `settings.json` or `hooks.json` again when the file or the whole account folder is
  gone. It used to leave the account without its rules, and doctor kept asking for the sync (ADR 0077).
- In a shell opened from a session, `sqd use` and `sqd which` say that the session's account stays in use there
  (ADR 0077).
- The command suggested after a typo corrects the right word when it stands twice, and never carries `--yes` over to
  the removal of another account (ADR 0077).
- `sqd usage` and `pick = "least-used"` no longer lose a limit that one session hits while another one draws its
  status line.

## [0.7.1] - 2026-12-25

### Fixed

- On a busy machine, or when `claude --version` left a process behind, squadrn could report `could not read
  the claude version` and stop `sqd sync` although the agent had answered.

## [0.7.0] - 2026-12-25

### Added

- `sqd use --next` switches to the Claude account of the pool with the most room, the one a limit
  notification names; add `--continue` to carry the conversation on (ADR 0063).
- `sqd account show` says how the account is really signed in: a claude.ai subscription, an OAuth
  token, an API key or ChatGPT, with the plan, the day the login ends, the email and the
  organization, and warns when that is not what the profile says. `sqd account list --status` does it
  for every account, without email and organization (ADR 0064).
- `sqd workspace remove` and `sqd account remove` take an entry out of the profile: they show the lines, ask,
  and leave every other line as it is. `sqd sync` then cleans up, and `sqd account purge` deletes the
  account's folder (ADR 0065).

### Changed

- Every suggestion of an account follows one rule: the most room in the fuller of the 5-hour and 7-day
  windows. The status line looked at the 5-hour window alone, so it could name an account whose week was
  used up while the notification named another. An account not used for hours now counts by its week
  instead of as unknown, so `pick = "least-used"` turns to it sooner (ADR 0063).
- In a workspace with `pick = "least-used"`, an account picked with `sqd use` stays until it hits its
  limit, not until `sqd use --reset`: following one notification used to turn the picking off (ADR 0063).
- `sqd use <account>` warns when that account is at its limit (ADR 0063).
- An account just added to the profile is `account.not_synced`, with `sqd sync` as the fix, in
  `sqd account show` and `sqd account login`, instead of `unknown account` (ADR 0064).

### Fixed

- In a workspace with `pick = "least-used"`, the command a limit notification gives, `sqd use <account>
  --continue`, found no session to resume: squadrn had already moved to that account (ADR 0063).
- `sqd account purge` refuses an account that was just added and not synced yet; it would have deleted its
  folder (ADR 0065).
- The guide's steps to share a profile published only the template: they left out the commit.
- Two `sqd account add` or `sqd workspace add` at the same moment could both report success and keep only
  one of the two changes. They now wait for each other, as every other command that writes does.

### Compatibility

- Accepts Codex below 0.185.0, up from 0.182.0, so `sqd sync` does not stop on the next Codex
  releases.
- Tested with Claude Code 2.1.358.

## [0.6.0] - 2026-12-25

### Deprecated

- The `advisor` key of a workspace: Claude Code turns the advisor off from January 5, 2027. `sqd
  sync` and `sqd doctor` warn about a workspace that sets it (`workspace.advisor_deprecated`), and
  `sqd doctor` exits 3 for it. The key still works until then, and squadrn stays quiet when
  `CLAUDE_CODE_ENABLE_DEPRECATED_ADVISOR=1` keeps the advisor on (ADR 0060).

### Fixed

- `claude remote-control` and `claude rc` start again in a workspace, and the sessions they serve get
  the workspace's settings. `claude self-hosted-runner` and `claude self-hosted-agent-proxy` run as
  commands instead of opening a session with their name as the prompt (ADR 0061).
- `install.sh` no longer replaces a newer squadrn with an older one. Run without `-s latest` on a
  machine that had the latest channel, it went back to the stable release without a word; it now
  stops before it downloads anything and prints the command for either choice. `SQUADRN_VERSION`
  still installs any version (ADR 0059).
- `sqd version` prints the update command of both channels for a squadrn from the install script. It
  gave only the stable one, which took users of the latest channel back.

## [0.5.0] - 2026-12-24

### Changed

- For a profile kept only on this machine, `sqd sync` also shows the lines of `AGENTS.md` changed
  since the last sync before it asks, since that file becomes the instructions of every Codex
  account. The first sync after this update shows the whole file once and asks; a script that
  syncs such a profile needs `--yes` (ADR 0058).

### Fixed

- `sqd ide vscode install` no longer overwrites a `claudeCode.claudeProcessWrapper` value you
  changed after squadrn set it: it warns and leaves the file as it is. Interrupted while it
  writes, it no longer leaves a value `uninstall` does not remove.
- `sqd sync` no longer overwrites a file saved while it was working out the plan, such as an
  account's `settings.json` that Claude Code writes at the same moment. It stops with
  `state.file_changed`, as it already did for a save after the plan was made.
- `sqd init` interrupted while it adds the `PATH` or completion line to the shell's startup file
  no longer leaves a line `sqd self uninstall` does not remove.
- `sqd ps` no longer shows `idle` for a session that is still working after its context was
  compacted in the middle of a turn, or after the gate or another `Stop` hook sent Claude back
  to work (ADR 0057).
- `guard-bash` checks the whole command in front of a syntax error. An error at the end of a
  list or block, as in `rm -rf ~ && echo $(( 1 + ))`, made it skip the commands before it,
  which the shell still runs. It also blocks a recursive `rm` of `~/.*`, `$HOME/.*` and `/.*`,
  and of `~/*/` (ADR 0056).

### Compatibility

- Tested with Codex 0.180.0.
- Tested with Claude Code 2.1.357.

## [0.4.1] - 2026-12-21

### Fixed

- `sqd doctor` run inside a session the shim started (by the agent, or in a shell the session
  opened) no longer fails with `shim.not_first`. The shim takes its folder off `PATH` for the
  agent, so that check could only fail there; doctor now prints an info line saying to run it
  in a new shell instead (ADR 0055).

## [0.4.0] - 2026-12-21

### Changed

- A profile kept only on this machine (no remote) no longer needs a commit. `sqd sync` shows
  the lines of `squadrn.toml` changed since the last sync and asks before it applies the
  folder as it is; `--yes` approves. `sqd account add` and `sqd workspace add` no longer
  commit to such a profile unless you pass `--commit`, so sqd never needs a Git identity or
  signing key in the profile folder; when git cannot commit there, `sqd init --template`
  leaves the template uncommitted instead of failing. A profile shared through a remote still
  stops with `profile.uncommitted` until the change is committed and approved (ADR 0054).

### Compatibility

- Tested with Codex 0.179.0.
- Tested with Claude Code 2.1.353.

## [0.3.1] - 2026-12-16

### Fixed

- `sqd use <account> --continue` now carries the conversation over to the new account. It
  passes `--fork-session`, so Claude Code continues as a copy in the new account's folder,
  where `/resume` and `claude --continue` find it, instead of asking whose session it is or
  writing on into the old account's folder.

## [0.3.0] - 2026-12-15

### Added

- Two release channels, like Claude Code's. `latest` gets every release as it ships:
  `brew install hoangthaininh/tap/squadrn@latest`, or the install script with `sh -s latest`.
  `stable`, the default of `brew install hoangthaininh/tap/squadrn` and of the install script,
  moves to a release once it has been out for a week without an open regression issue.
  `sqd version` names the cask to upgrade.

- `sqd doctor` notes, as info, when Claude Code's managed settings sign you in to your
  company's LLM gateway: every account then goes through it, and squadrn cannot keep them
  apart.

### Compatibility

- Tested with Claude Code 2.1.347.

## [0.2.0] - 2026-12-15

### Added

- When a turn stops because an account hit its limit, the terminal shows a desktop
  notification that names the account of the workspace's pool to switch to, such as
  `acme-claude hit its 5-hour limit until 14:30 · sqd use acme-claude-2 --continue`.
  `sqd use`, `sqd usage` (and `--json`) and the status line mark the account
  `limited until 14:30`, and the status line no longer suggests a limited account.
- A workspace key `pick = "least-used"` starts each new `claude` on the account of the pool
  with the most room by the status line readings, never a limited one; `sqd use <account>`
  still wins until `sqd use --reset`. `sqd which` shows how the account was picked
  (`picked` row, `picked_by` in `--json`). squadrn before 0.2.0 refuses the key.
- `sqd ps` lists the Claude Code sessions of your accounts and what each one is doing:
  `working`, `waiting` for a permission answer, `idle`, `limited` (with the account to
  switch to), `failed` or `stale`. `--all` adds sessions that ended in the last day, and
  `--json` prints them for scripts. Only the state, folder and account are recorded, never
  a prompt; `sqd sync` deletes records older than a week.
- `sqd doctor --report` prints a Markdown bug report with account, workspace and client
  names, folders, emails and anything shaped like a token replaced, ready to paste into an
  issue. The bug report template asks for it instead of `sqd doctor --json`.
- `sqd use <account> --continue --pick` lists this folder's last sessions of the account used
  before, with their time and size, and asks which one to resume. Transcripts are never read.
- `sqd help [command] --json` describes every command, its flags and examples as JSON, for
  scripts and agents.

## [0.1.0] - 2026-12-15

### Fixed

- `sqd account purge` tells you to sign the account out first only while its agent reports
  it signed in; after `claude auth logout` or `codex logout` it goes straight to the
  deletion.

## [0.1.0-rc.5] - 2026-12-14

### Added

- `sqd doctor` shows the plan each Claude account is signed in on, and warns with
  `auth.plan_mismatch` when the profile says another plan (ADR 0045).
- `sqd doctor` names the folders of accounts no longer in the profile, with
  `sqd account purge <name>`.
- `sqd workspace add` asks which Claude account to use when the profile has several, and the
  error in a script lists them.

### Fixed

- `install.sh` ends with `Next: sqd init`, which asks for a team profile or starts from the
  template, instead of `sqd init --template`.
- `workspace add` writes a folder under your home as `~/…` also when `$HOME` goes through a
  symlink.
- `self uninstall` lists a startup file it takes two lines out of once.
- On Linux, `sqd doctor` and `sqd init` report missing `bwrap` and `socat` on one line with
  the command that installs `bubblewrap` and `socat` through the machine's package manager.
  The new code is `dependency.sandbox_missing`; before, they suggested `open`, which Linux
  does not have.

## [0.1.0-rc.4] - 2026-12-14

### Changed

- On a terminal, `sqd init` guides you to a first session. It offers to add a Claude account,
  use the current folder as a workspace, sync and sign in, and Enter takes each default.
  Answering no stops and prints the commands that remain. `--yes` keeps `init` a script
  (ADR 0044).
- `account add` defaults `--auth` to `subscription`. `plan` is optional for a Claude account:
  without it, the tiers `fast`, `balanced` and `deep` run `haiku`, `sonnet` and `opus`. The
  tier table that `account add` writes for `pro` now runs Opus for `deep`.
- `workspace add` defaults `--dir` to the current folder. It also defaults `--claude` to the
  profile's Claude account when there is only one.
- A profile with no remote commits and approves what `sqd` appends. A profile with a remote
  asks, and commits only with `--commit` or a yes typed at the terminal. On a terminal,
  `sync` shows an uncommitted edit of a local profile and offers to commit it.
- `sqd` with no argument shows the current folder's workspace and accounts, and the next
  command. `sqd env` is hidden from the help and still works.
- `sqd init` run again on a set-up machine ends with `sqd doctor`.
- Commands that take no argument no longer offer file names on Tab.

### Added

- Sessions find squadrn's folders through their account, whatever `$HOME` they get
  (ADR 0043). `sqd doctor` warns when that record is stale.

## [0.1.0-rc.3] - 2026-12-11

### Added

- Account pools, and `sqd use` to pick a workspace's account on this machine, with
  `--continue` to resume the last session on another account.
- `sqd usage` shows each account's latest 5-hour and 7-day rate-limit usage.

## [0.1.0-rc.2] - 2026-12-11

### Changed

- Agents and hooks run on a snapshot of the profile that you approved. `sync` refuses a
  profile commit nobody approved, and changes that are not committed (ADR 0037).
- Sharper `doctor` output, Tab completion, and hints you can run as printed.

### Fixed

- Closed ways around the workspace guard and `guard-bash`.

## [0.1.0-rc.1] - 2026-12-09

First pre-release.

- Shims for `claude` and `codex` that start each agent with the account of the current
  folder's workspace.
- The `squadrn.toml` profile, shared through Git, with `init`, `account`, `workspace`,
  `profile`, `sync`, `doctor`, `which`, `run`, `env`, `ide` and `secret` commands.
- The core plugin, with the `guard-bash`, workspace guard and `gate-typecheck` hooks.
- Secret references for API keys (pass, Keychain, 1Password, environment), never stored.
- `self uninstall`, `install.sh`, signed releases with checksums and an SBOM.

[Unreleased]: https://github.com/hoangthaininh/squadrn-cli/compare/v0.11.0...HEAD
[0.11.0]: https://github.com/hoangthaininh/squadrn-cli/compare/v0.10.0...v0.11.0
[0.10.0]: https://github.com/hoangthaininh/squadrn-cli/compare/v0.9.0...v0.10.0
[0.9.0]: https://github.com/hoangthaininh/squadrn-cli/compare/v0.8.0...v0.9.0
[0.8.0]: https://github.com/hoangthaininh/squadrn-cli/compare/v0.7.1...v0.8.0
[0.7.1]: https://github.com/hoangthaininh/squadrn-cli/compare/v0.7.0...v0.7.1
[0.7.0]: https://github.com/hoangthaininh/squadrn-cli/compare/v0.6.0...v0.7.0
[0.6.0]: https://github.com/hoangthaininh/squadrn-cli/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/hoangthaininh/squadrn-cli/compare/v0.4.1...v0.5.0
[0.4.1]: https://github.com/hoangthaininh/squadrn-cli/compare/v0.4.0...v0.4.1
[0.4.0]: https://github.com/hoangthaininh/squadrn-cli/compare/v0.3.1...v0.4.0
[0.3.1]: https://github.com/hoangthaininh/squadrn-cli/compare/v0.3.0...v0.3.1
[0.3.0]: https://github.com/hoangthaininh/squadrn-cli/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/hoangthaininh/squadrn-cli/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/hoangthaininh/squadrn-cli/compare/v0.1.0-rc.5...v0.1.0
[0.1.0-rc.5]: https://github.com/hoangthaininh/squadrn-cli/compare/v0.1.0-rc.4...v0.1.0-rc.5
[0.1.0-rc.4]: https://github.com/hoangthaininh/squadrn-cli/compare/v0.1.0-rc.3...v0.1.0-rc.4
[0.1.0-rc.3]: https://github.com/hoangthaininh/squadrn-cli/compare/v0.1.0-rc.2...v0.1.0-rc.3
[0.1.0-rc.2]: https://github.com/hoangthaininh/squadrn-cli/compare/v0.1.0-rc.1...v0.1.0-rc.2
[0.1.0-rc.1]: https://github.com/hoangthaininh/squadrn-cli/releases/tag/v0.1.0-rc.1
