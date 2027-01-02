# Checking the shim's and launcher's assumptions on a real machine

- Date: 2026-12-05
- OS: macOS 15.8.3, x86_64
- Claude Code: 2.1.337, from the native installer (`~/.local/bin/claude` →
  `~/.local/share/claude/versions/2.1.337`)
- Codex: codex-cli 0.171.0, from `npm install -g` under nvm (`<nvm-node>/bin/codex`)
- squadrn: a binary built from `main` at `1f79b3d`

Setup: a throwaway squadrn machine, placed with `SQUADRN_HOME` in a scratch folder. The
profile has the workspace `acme` (claude `acme-claude`, codex `acme-codex`, `tier = "fast"`)
and `globex` (claude `globex-claude`). The shim folder is first on `PATH` and points at the
fresh build. Every account folder is new and signed out, so no check spends tokens. No
credential file was read. The real `HOME` and `~/.claude` were not changed.

`scripts/verify-assumptions.sh` runs with `bash`, as the spec requires. Its full report is in
the appendix at the end of this file.

## 1. The shim finds the real binary with the native installer, Homebrew, and after a self-update

**How it was checked**

- Run `sqd which claude` and `claude --version` through the shim.
- Compare `claude doctor` run directly and through the shim.
- Simulate a native-installer self-update: point the `bin/claude` link at `versions/<new>`
  between two runs.

**Results**

- Native installer:
  - the shim picks `~/.local/bin/claude` and runs `2.1.337`;
  - `claude doctor` gives the same result as when run directly
    (`Path: ~/.local/share/claude/versions/2.1.337`, `Auto-updates: enabled`).
- After the link changes, the next run through the shim starts the new version at once. The
  shim looks up `PATH` on every run and caches no path.
- Homebrew: the `claude-code` cask was not installed on the machine; the project owner chose
  to skip this check.
- No real update was available to try `claude update` through the shim.
- Also found: `claude doctor` in a new account folder reports `Config install method:
  unknown`, with the warning "Running native installation but config install method is
  'unknown'". The default `~/.claude` folder reports `native`. The install method is recorded
  per `CLAUDE_CONFIG_DIR`.

**Verdict:** pass with the native installer and the link swap. Homebrew skipped by the project
owner's choice. A real update not tried, since no new release was out.

## 2. Claude Code and Codex work when started through links named `claude` and `codex`

**How it was checked:** in `ws/acme/api`, run through the shim `claude --version`,
`codex --version`, `claude auth status`, `claude daemon status`, `claude mcp list`,
`claude plugin list` and `codex login status`. Also start a background session with
`claude --bg` (section 7).

**Results**

- Every command runs and prints its own output:
  - `claude --version`: `2.1.337 (Claude Code)`;
  - `codex --version`: `codex-cli 0.171.0`;
  - `auth status`: `"loggedIn": false`, `"authMethod": "none"`;
  - `codex login status`: `Not logged in`.
- `claude plugin list` lists `squadrn-core@inline` from `core/<version>/plugins`, so the core
  plugin loads through `CLAUDE_CODE_PLUGIN_DIRS`.
- The background session started through the shim runs in the right folder and stops at
  "Not logged in".

**Verdict:** pass.

## 3. Arguments: kept as given for subcommands that open no session, `--settings` and `--setting-sources` inserted right after the command name for those that do; `agents.toml` compared with `--help`

**How it was checked**

- The script compares `claude <sub> --help` with
  `claude --settings f --setting-sources user <sub> --help` for each subcommand, then tries
  the flags after the subcommand.
- Through the shim, run the non-session commands above and `claude accept-program`.
- A session command through the shim: `claude --bg "reply ok"`.
- For `daemon`, `attach`, `logs`, `stop`, `rm` and `respawn`: run only the form without
  leading flags, or with `--help`.
- Compare the Commands section of `claude --help` and `codex --help` with
  `internal/compat/agents.toml`.

**Results**

- Flag placement in Claude Code 2.1.337 is as the spec describes:
  - `daemon`, `attach`, `logs`, `stop`, `kill`, `rm` and `respawn` lose their meaning with
    leading flags: that form prints the root command's Usage, so Claude treats them as a
    prompt;
  - the other subcommands keep their meaning;
  - flags after `auth status`, `plugin list` and `mcp list` are refused
    (`error: unknown option '--settings'`).
- Through the shim, `claude daemon status` prints the real daemon status (`not running`,
  `sock dir: …`). The shim kept the arguments as given; had it inserted flags before the
  subcommand, Claude would have treated `daemon status` as a prompt.
- Session command: the background session through the shim starts normally with
  `--settings <file> --setting-sources user` before `--bg`.
- `claude --help` has one subcommand missing from compat: `accept-program` ("Let Claude Code
  run a moved or newly installed program, such as git or bwrap"). It opens no session.
  Through the shim it gets the leading flags, yet runs correctly ("Nothing to accept."),
  because the leading-flag form keeps its meaning. The trailing-flag form is refused. The
  non-session list in compat therefore lacks one entry, which causes no failure yet.
- `codex --help` 0.171.0 lists many subcommands missing from compat:
  - `agents`, `app-server`, `remote-control`, `app`, `sandbox`, `debug`, `apply`, `queue`,
    `archive`, `delete`, `migrate-rollouts`, `migrate-nfs-db`, `unarchive`, `cloud`,
    `exec-server`, `help`;
  - plus `exec`, `review`, `resume` and `fork`, which open sessions.

  Codex accepts `-c` in both positions with every subcommand tried, so inserting
  `-c model=…` breaks none of them.
- If the shim treated every subcommand in the Commands section as non-session, as the spec
  describes for the `--help` cache, `exec`, `review`, `resume` and `fork` would lose the
  workspace's `-c model=…`.
- The Commands section of `codex --help` has wrapped description lines: the script misread
  the words `the`, `most` and `working` as commands. The parser in `sync` must handle the
  wrapping.
- The Codex checked was 0.171.0, older than the 0.173.0 the spec named.

**Verdict:** partial pass.

- Pass: flag placement, keeping arguments, inserting flags for session commands.
- Fail: the subcommand lists are out of date against the installed versions (Claude lacks
  `accept-program`, Codex lacks many), and the cache rule "every subcommand in Commands opens
  no session" is wrong for Codex.

## 4. Unsetting the credential variables, setting `ANTHROPIC_CONFIG_DIR` per account, and Claude Code honoring `ANTHROPIC_CONFIG_DIR`

**How it was checked:** for each variable, set a fake value, then compare `claude auth status`
(no network, no tokens) outside every workspace and in `acme` through the shim.
`ANTHROPIC_CONFIG_DIR` points at a folder with a fake active `oidc_federation` profile. The
script checks `ANTHROPIC_CONFIG_DIR` on its own, without the shim.

**Results**

| Fake variable | Outside a workspace | In `acme` through the shim |
| --- | --- | --- |
| `ANTHROPIC_API_KEY` | `loggedIn: true`, `api_key` | `loggedIn: false`, `none` |
| `ANTHROPIC_AUTH_TOKEN` | `loggedIn: true`, `oauth_token` | `loggedIn: false`, `none` |
| `CLAUDE_CODE_OAUTH_TOKEN` | `loggedIn: true`, `oauth_token` | `loggedIn: false`, `none` |
| `CLAUDE_CODE_USE_BEDROCK=1` | `third_party`, `bedrock` | `none`, `firstParty` |
| `ANTHROPIC_CONFIG_DIR` (OIDC profile) | `loggedIn: true`, `oauth_token` | `loggedIn: false`, `none` |

- `sqd which claude` lists all 13 unset variables and `ANTHROPIC_CONFIG_DIR=<account>/anthropic`.
- Script: no profile gives `none`, a fake profile gives `oauth_token`. Claude Code reads the
  profile from `ANTHROPIC_CONFIG_DIR`.

**Verdict:** pass.

## 5. Does a `--settings` file merge with or replace `permissions.allow` and `sandbox.network.allowedDomains`

**How it was checked**

- Account layer (`acme-claude/settings.json`):
  `permissions.allow = ["Bash(echo sqd-account-layer:*)"]`, `sandbox.enabled = true`,
  `sandbox.network.allowedDomains = ["sqd-account-layer.example.com"]`.
- Workspace layer (`workspaces/acme/settings.json`, loaded with `--settings` through the
  shim): `permissions.allow = ["Bash(echo sqd-workspace-layer:*)"]`,
  `sandbox.network.allowedDomains = ["sqd-workspace-layer.example.com"]`.
- `/permissions` and `/sandbox` run locally without calling a model, so they work in a
  signed-out account.
- `/permissions`: in `ws/acme/api`, start a background session through the shim with
  `claude --bg "/permissions"`, then read the screen with `claude logs <id>`.
- `/sandbox`: start a background session with `claude --bg "/sandbox"`, attach with
  `claude attach <id>` in a pty (a 250×200 window), switch to the Config tab with the arrow
  keys, then read the screen.

**Results**

- The Allow tab of `/permissions` lists both `Bash(echo sqd-account-layer:*)` and
  `Bash(echo sqd-workspace-layer:*)`.
- The Config tab of `/sandbox`: `Hosts allowed: sqd-account-layer.example.com,
  sqd-workspace-layer.example.com`.
- The Config tab also lists the workspace's `--settings` file under "Writes denied", next to
  the account's `settings.json`. Claude Code treats it as a settings source and keeps the
  sandbox from writing to it.
- Note: one try with an interactive (not background) session in a new account went to the
  theme and sign-in screens and opened the browser at the sign-in page. No credentials were
  entered. Background sessions skip that step.

**Verdict:** pass. `--settings` merges both `permissions.allow` and
`sandbox.network.allowedDomains` with the account's settings; it does not replace them.

## 6. The shim does not call itself again when an agent is installed through a version manager

**How it was checked**

- The machine has only a global npm install under nvm; no mise, asdf or volta.
- Run `codex --version` and `codex login status` through the shim.
- Read the launcher `@openai/codex/bin/codex.js` to see how it finds the real binary.
- The mise or asdf loop, where a version manager's shim puts the shim folder back on `PATH`,
  already has the test `shim_no_recursion_with_version_manager.txtar`.

**Results**

- Codex through the shim runs normally.
- `codex.js` builds an absolute path to the native binary in `vendor/<triple>/bin/codex`, then
  replaces the process with `process.execve`. It does not look up `codex` on `PATH` again, so
  it cannot come back to the shim.
- nvm only adds the node version's `bin` folder to `PATH` and has no shims of its own.
- Claude Code was installed with the native installer, not through a version manager.

**Verdict:** pass with global npm and nvm. Not checked with mise, asdf or volta, which the
machine does not have.

## 7. The launcher through `processWrapper`: background sessions run with the workspace's account, and are refused in another workspace's folder

**How it was checked**

- Two throwaway accounts, `acme-claude` and `globex-claude`, each with a `settings.json`
  holding `"processWrapper": "<logging script>"`. The script logs the working folder, the
  arguments, `SQUADRN_WORKSPACE` and `CLAUDE_CONFIG_DIR`, then runs
  `exec squadrn internal launch "$@"`.
- The test folders are marked trusted in the throwaway account's `.claude.json`, since
  `claude --bg` refuses an untrusted folder.
- Run 1: in `ws/acme/api`, run `claude --bg "reply ok"` through the shim.
- Run 2: simulate a dispatch to another workspace, like agent view's `@<repo>`. In
  `ws/globex`, run the real binary directly with `SQUADRN_WORKSPACE=acme` and the
  `CLAUDE_CONFIG_DIR` of `acme-claude`: `claude --bg "reply ok"`.
- The accounts are signed out, so the sessions stop at "Not logged in" and spend no tokens.
  Both sessions and the daemon were stopped afterwards.

**Results**

- Claude Code calls the launcher for:
  - the background service: `claude daemon run --origin transient --spawned-by {…}`, with
    `$HOME` as the working folder;
  - each waiting "spare" session process:
    `… --bg-pty-host … -- <launcher> … --bg-spare <claim.sock>` and
    `… --bg-spare <claim.sock>`, with `/tmp/cc-daemon-<uid>/<id>/spare` as the working folder.

  Every call carries `SQUADRN_WORKSPACE=acme` and the `CLAUDE_CONFIG_DIR` of `acme-claude`.
- Run 1: the background session claims a spare process and runs in `ws/acme/api` with the
  account `acme-claude`. The right account.
- Run 2: the background session claims another spare and runs in `ws/globex` with the account
  `acme-claude`. The launcher sees only the spare folder, never `ws/globex`, so it refuses
  nothing. The log has no call with the session's folder, and no `launch.wrong_workspace`.
- The session's folder is assigned only when the spare is claimed, after the launcher has
  finished.
- Docs (Corporate launcher): the value of `processWrapper` is a string; the argument list is
  inside the string, as space-separated words or a JSON array written as a string. The docs
  do not say what working folder the wrapped process gets.

**Verdict:** fail.

- Pass: a background session opened in a workspace runs with that workspace's account.
- Fail: the launcher cannot refuse a session in another workspace, because it never sees the
  session's folder. INV-10 cannot be enforced by comparing the working folder in the launcher.

## Re-check on Claude Code 2.1.341

On 2026-12-10, on the same macOS 15.8.3 x86_64 machine, `scripts/verify-assumptions.sh` ran
again with Claude Code 2.1.341 and codex-cli 0.171.0, spending no tokens. Every verdict
matched the report in the appendix: the same seven background-session commands lose their
meaning after a leading flag, flags after a read-only subcommand are still refused, and the
`auth status` fields, `ANTHROPIC_CONFIG_DIR`, one daemon per config folder and `codex -c` in
both positions are unchanged. The one FAIL, `accept-program`, came from the script's own list
of subcommands, which now includes it; `agents.toml` already had it. Sections 1 to 7 were not
repeated; `max_version` moves to 2.1.341 on this evidence.

## Re-check on Claude Code 2.1.346 and codex-cli 0.177.4

On 2026-12-14, on the same macOS 15.8.3 x86_64 machine, `scripts/verify-assumptions.sh` ran
with Claude Code 2.1.346 and codex-cli 0.177.4 (installed in a scratch folder ahead of the
machine's 0.171.0), spending no tokens. Every verdict matched the 2.1.341 re-check: the same
seven background-session commands lose their meaning after a leading flag, flags after a
read-only subcommand are still refused, no subcommand is missing from `agents.toml`, and the
`auth status` fields, `ANTHROPIC_CONFIG_DIR`, one daemon per config folder and `codex -c` in
both positions are unchanged. `shell-credential-env` was INFO only because the shell already
had `ANTHROPIC_CONFIG_DIR`, which the shim unsets. `docscheck -commands` found no new
subcommand; codex-cli 0.177.4 refuses `apply` and `cloud`, which stay in `non_session` for the
older releases in range. Sections 1 to 7 were not repeated; `max_version` moves to 2.1.346 for
Claude Code and to 0.177.4 for Codex, whose ceiling moves to 0.182.0, on this evidence.

## Trial of v0.1.0-rc.4 as released

On 2026-12-14, on the same macOS 15.8.3 x86_64 machine, the published `v0.1.0-rc.4` went
through a first run in an empty home, with the real Claude Code 2.1.346 and codex-cli 0.177.4
on `PATH`, signed out, spending no tokens.

- `install.sh` with `SQUADRN_VERSION=0.1.0-rc.4` verified the cosign signature of
  `checksums.txt`, then the archive's checksum, and installed `squadrn` and `sqd`.
- `sqd init`, answered on a pseudo-terminal, went as ADR 0044 describes. It started from the
  template, added the PATH and completion lines, added account `personal` without a plan
  and committed it. It named the folder `Acme Web` as workspace `acme-web`, then synced
  seven changes and offered the sign-in.
- `claude auth status` through the shim ran in the account's folder and reported signed out.
  `sqd doctor` found the shim first on `PATH`, Claude Code in the tested range and the core
  plugin `0.1.0-rc.4` loaded, and failed only on the sign-in.
- `sqd self uninstall --yes` left `~/.zshrc` byte for byte as before, removed the binary,
  the links and the state. It kept the profile, `config.toml` and the account folder, as
  documented.
- `scripts/verify-assumptions.sh` gave the same verdicts as the 2.1.346 re-check above,
  with no FAIL.

The trial found three small faults, fixed after this release:

- the installer's last line still said `init --template`;
- `workspace add` wrote a folder under a symlinked `$HOME` as an absolute path;
- `self uninstall` listed `~/.zshrc` twice.

Not covered here: anything that needs a signed-in account, and Fedora.

## Daily use on a signed-in machine

On 2026-12-14, `0.1.0-rc.4.29d1dab` (main after rc.4) ran on the same macOS 15.8.3 x86_64
machine with its real setup:

- a local profile with no remote;
- two claude.ai accounts on a team plan, here `acct-a` and `acct-b`, both in the pool of one
  workspace that covers `~/Workspace`;
- Claude Code 2.1.346.

No session was opened, so no tokens were spent. No credential file was read. Every writing
command ran with `--dry-run`, except one `sqd use` switch, which was switched back.

- `sqd doctor`: every check passed. The shim is first on `PATH`, Claude Code is in range,
  both accounts are signed in, and the core plugin is loaded with its hooks on this binary.
- **Two accounts kept apart through the shim.** In the workspace, `claude auth status` gave
  the `configDirectory` of the account in use. In `~/Downloads`, outside every workspace, it
  gave `~/.claude`. This settles the item "two Claude accounts, each workspace reports the
  right one" for macOS.
- `sqd use acct-a`, then `sqd use acct-b`: `claude auth status` followed each switch at once.
  `sqd usage` and `sqd use` showed real 5-hour and 7-day readings with reset times.
- `guard-bash`, fed the PreToolUse JSON a session sends:
  - it let `ls -la` and `go test ./...` through;
  - it blocked `cat .env`, `bash -c "cat .env.local"`, `git push --force origin main`,
    `git push -f` and `curl … | sh`, each with its reason.
- `guard-workspace` let prompts through in the workspace and outside every workspace.
  `sqd statusline` printed `work (acct-b) · 5h 12% ↻17:41 · 7d 40%` for sample input.
- `--dry-run` of `sync`, `init`, `account add`, `ide vscode install` and `self uninstall`
  printed their plans and changed nothing. Tab completion of `sqd use` offered both accounts.

Findings, handled by ADR 0045:

- `claude auth status` has `"subscriptionType": "team"`, which the CLI reference does not
  list. `doctor` now shows it and warns when the profile's `plan` differs.
- `workspace add` with two Claude accounts did not name them.
- Folders of two removed accounts were left behind, and `doctor` did not mention them.

Not covered: anything inside a live session (the plugin in `/context`, a hook blocking in a
session, the gate), Codex (no Codex account on this machine), writing the VS Code setting,
and Fedora.

## A clean Ubuntu 24.04 in a container

On 2026-12-14, a clean `ubuntu:24.04` container (linux/amd64, a normal user, bash) ran
`install.sh` of v0.1.0-rc.4, then the build of main. Claude Code 2.1.346 was installed with
its own installer, and Codex 0.177.4 with npm. Nothing was signed in, so no tokens were spent.

- `install.sh` verified the checksum. With no cosign on the machine, it said so: the
  signature was not checked.
- Guided `sqd init` on a pty wrote both lines to `~/.bashrc`: the shims on `PATH`, and tab
  completion for bash. The folder `~/code/Shop API` became workspace `shop-api`. The profile
  commits, the sync of 7 changes and the sign-in offer all worked.
- Through the shim, `claude auth status` gave the account's folder in the workspace and
  `~/.claude` in `~`. `codex` ran.
- `guard-bash` gave the same results as on macOS.
- `scripts/verify-assumptions.sh` passed the Linux items: a clean shell,
  `ANTHROPIC_CONFIG_DIR`, one daemon per config dir, and `codex -c` in both positions. It
  failed only for the missing sandbox packages.
- `sqd self uninstall` left `~/.bashrc` exactly as before.

Finding: without `bwrap` and `socat`, `doctor` suggested `open https://…`, which Linux does
not have. `init` said to install `bwrap`, a program and not a package. The script suggested
`dnf` on Ubuntu. Now one line, `dependency.sandbox_missing`, names both and gives the install
command of the machine's package manager: `sudo apt-get install bubblewrap socat` on Ubuntu.
After running it, `doctor` passed the sandbox check.

## Tokens of `claude setup-token` on Claude Code 2.1.352

**How it was checked:** on Linux, 2026-12-31, with made-up tokens, throwaway `CLAUDE_CONFIG_DIR` folders and the network
blocked (ADR 0078).

**Results**

- With any value in `CLAUDE_CODE_OAUTH_TOKEN`, `claude auth status` says `loggedIn: true`, `oauth_token` and
  `loginExpiresAt: null`, and names no email, organization or plan. With an `apiKeyHelper` it says `api_key_helper`.
- No file in the account's folder held the value afterwards.
- The background service and its spare sessions have the token of the process that started the service. When that had
  none, a session sent later from a shell with a token shows `Auth token: none`.
- Through squadrn, with `secret = "env:..."`: `claude auth status` says `oauth_token`. `claude --bg` with the variables of a
  session, where Claude Code has taken the token out, starts a background service that has it, and so do its spare
  sessions. The value is on no command line and in no file under the home folder. Without the secret, `claude` stops with
  `secret.unresolved`, and `claude --version` and `claude setup-token --help` still run.

**With a real token** in `pass`, through squadrn, on the same day and version:

- `claude -p` and `claude --bg` both got an answer from the model.
- `claude auth status` still names no email, organization or plan, and `loginExpiresAt` is `null`.
- The status line has `rate_limits`: `sqd usage` shows both windows after the background session.
- Nothing shaped like a token is in the files of squadrn, its accounts and its profile (`.credentials.json` was not opened)
  or on a command line.

The account's folder also held a claude.ai login then. Claude Code takes the variable before it (Authentication,
"Authentication precedence"); a run without that login was not tried.

**Not checked:** `pass` with `--pinentry-mode=error` against a locked key, the macOS Keychain, and the day a token ends.

## An account that is the user's own `~/.claude`

On 2026-12-31, on Ubuntu with Claude Code 2.1.352, for ADR 0079. `scripts/verify-assumptions.sh --with-background` ran the
first five in a throwaway HOME, with a token that is none and no network, so no session reached a model:

| Check | Result |
| --- | --- |
| Background session with `CLAUDE_CONFIG_DIR` unset, `--settings` and `CLAUDE_CODE_PROCESS_WRAPPER` | The hook and the status line of the settings run, and so does the user's own hook. The service and its spare processes go through the launcher |
| The user's `settings.json` afterwards | Unchanged, byte for byte |
| Then `claude --bg` without any of it, in another folder | The service stays and the session has none of the workspace's environment, **only because** the test's launcher takes it out of `daemon run` |
| Then a session of a second workspace with the same account | It has its own workspace, **only because** the settings name it in `env` |
| A service that a plain `claude` started, then a session with the settings | Claude Code replaces the service with one that goes through the launcher, and keeps the first session |

Without those two measures, the third and the fourth session both had the `SQUADRN_WORKSPACE` of the first. squadrn 0.8.0
had this fault for two workspaces that share an account: `guard-workspace` refused every prompt of the second one's
background sessions. #154 fixed it with the second measure.

By hand, in agent view:

- `claude agents` in a parent folder, opened without squadrn, `@<repo>` into the workspace's repository: the session has
  neither the settings nor the core plugin.
- The same view with `CLAUDE_CODE_PLUGIN_DIRS` alone: the session has the plugin, and no `SQUADRN_WORKSPACE`.
- The view opened with the settings and `CLAUDE_CODE_PLUGIN_DIRS`, `@<repo>` into another repository: the session has both.

Then squadrn itself, built from this change, in a throwaway HOME with a `~/.claude` that has settings, a hook and a
skill. Nobody was signed in: a stand-in answered `claude auth status`, and everything else was the real `claude`.

| Check | Result |
| --- | --- |
| `sqd account adopt`, `--undo`, adopt again, `sqd self uninstall --purge` | `settings.json` and the skill are unchanged, byte for byte. The service is stopped |
| `claude plugin list` and `claude --bg` in the workspace | The core plugin is loaded, the session has the workspace's name, and the user's own hook runs. `CLAUDE_CONFIG_DIR` stays unset |
| The environment of the background service | Of squadrn's variables only `CLAUDE_CODE_PROCESS_WRAPPER` |
| `claude --bg` outside afterwards | No workspace, no plugin of squadrn's |
| A session in the workspace with the plugin but without its settings, `-p` and `--bg` | `guard-workspace` stops the prompt with `launch.no_settings`. Outside every workspace the same prompt goes on |

Not checked: the macOS Keychain with a signed-in account, Remote Control, and any session that reaches a model.

## Safety levels

On 2026-12-31, on Ubuntu with Claude Code 2.1.352, for ADR 0080. Real sessions in a throwaway home, against a stand-in for
the Messages API on the same machine that answers with a chosen tool call, so nothing reached a model.

How Claude Code combines the account's `settings.json` and the `--settings` file:

| Tried | In neither | Only in the account's | Only in `--settings` |
| --- | --- | --- | --- |
| Reading `.env` with `Read(.env*)` denied | read | refused | refused |
| `--dangerously-skip-permissions` with `disableBypassPermissionsMode` | runs | asks | asks |
| A command's network namespace with `sandbox.enabled` | the machine's | its own | its own |

`sandbox.network.allowedDomains` alone does not turn the sandbox on.

What `env` in a repository's `.claude/settings.json` gives a hook:

| Variable | The repository's value reaches the hook |
| --- | --- |
| `CLAUDE_PROJECT_DIR`, `CLAUDE_CONFIG_DIR`, `HOME`, `XDG_STATE_HOME`, `XDG_DATA_HOME` | no |
| `SQUADRN_WORKSPACE` | yes, unless the `--settings` file names it |
| `SQUADRN_HOME`, `SQUADRN_PROFILE_DIR`, `CODEX_HOME`, `CLAUDE_PLUGIN_ROOT`, `PATH` | yes |

Then squadrn itself, three workspaces on one account and a folder outside them:

| | `off` | `basic` | `full` | Outside |
| --- | --- | --- | --- | --- |
| Read `.env` | read | refused | refused | refused |
| `git push origin +main`, allowed by the user | runs | `guard-bash` | `guard-bash` | `guard-bash` |
| An allowed command in the sandbox | no | no | yes | yes |
| `--dangerously-skip-permissions` | runs | asks | asks | asks |
| `sqd internal secret-resolve`, allowed by the user | `guard-bash` | `guard-bash` | `guard-bash` | `guard-bash` |

A repository in the `full` workspace that names the `off` one in its `env` is still stopped by `guard-bash`.

Not checked: macOS, and a Codex session with a level below `full`.

## Messages between sessions of several accounts

On 2026-12-31, on Ubuntu with Claude Code 2.1.352, for ADR 0082. Short real sessions with `claude -p` that stayed open,
outside every workspace with `crossSessionInbound` in `--settings`, and in a workspace with `cross_session = true`:

| Tried | Result |
| --- | --- |
| `crossSessionInbound = "accept"` in `--settings`, `"refuse"` in the account's `settings.json` | accepts |
| `ListAgents`, and `SendMessage` by name, to a session of the same account | listed; delivered and answered |
| The same to a session of another account | not listed; `No agent named '…' is reachable` |
| `SendMessage` to `uds:` and the socket of a session of another account | delivered and answered |
| `SendMessage` to a session with squadrn's default settings | refused, also by address |
| A session that got work this way and gives it to a subagent | works, and answers |
| `SessionStart` and `UserPromptSubmit` of a session with `--name` | `session_title` in the input, `CLAUDE_CODE_MESSAGING_SOCKET` set |
| A `SessionStart` hook in the `--settings` file that prints text | Claude has the text, and ran `sqd ps --peers` first |
| "Ask backend, my other session, …" in a workspace, `backend` on another account, nothing said about squadrn | 3 of 3: `sqd ps --peers`, the question by address, the right answer |

The words of the note decide. One that only named the command lost to the "no other Claude session is running" of
`ListAgents`: Claude looked for peers in 0 of 7 sessions (five of Haiku 5.5, two of Sonnet 5.5), and in 7 of 7 once the note
said to look even then.

On 2027-01-02, for ADR 0083, in a throwaway home with a stand-in for the model, and each session in a terminal of its own
(a pty):

| Tried | Result |
| --- | --- |
| `sqd start`, an invalid name, then a name and Enter | asks again, then opens Claude Code in `.claude/worktrees/<name>` |
| `sqd start` while the account in use has a session open | offers the other account |
| The same name while it is open | refused, with its account and folder |
| Two such sessions on two accounts, one messages the other by address | delivered and answered, both shown in the terminals |
| `--worktree` from a subfolder, and from inside another worktree | a worktree of the main repository |
| `sqd start` with an account that was never asked about the repository | Claude Code refuses and says to run `claude` there once |
| Esc while Claude answers (Claude Code 2.1.352), then `sqd ps` | `idle` within 3 seconds; with squadrn 0.10.0 still `working` after 20 |
| A plugin with an `Interrupt` hook in Claude Code 2.1.293, which has no such event | its other hooks run |

Not checked: macOS.

On 2027-01-02, for ADR 0087, on Linux, real Claude Code 2.1.293 and 2.1.352 in a throwaway home with an API-key account and a
stand-in for the model. The results were the same in both versions, and with ADR 0087 in 2.1.358 too:

| Tried | squadrn 0.10.0 | With ADR 0087 |
| --- | --- | --- |
| `claude --settings mine.json -p`, the workspace sets a model and the file a language | only the language | both |
| `claude -p` inside a session | without the workspace's model | with it |
| `claude -p` on a terminal in a repository never trusted, whose settings have a hook and another `ANTHROPIC_BASE_URL` | the hook ran, and the account's key went to the other address | neither |
| A session whose plugin folder is gone | no squadrn hook ran | they ran |
| `claude auth status` with each of the three new provider switches | that provider | the account's |

Not checked: macOS, and an editor extension that starts Claude Code with `-p`.

On 2027-01-02, for ADR 0088, on Linux, real Claude Code 2.1.293 and 2.1.358 after a real `sqd sync` with `toolchains = ["npm"]`, and
a stand-in for the model that asks for the tool calls. Both versions gave the same results:

| Tried with `-p`, mode `acceptEdits` | squadrn 0.10.0 | With ADR 0088 |
| --- | --- | --- |
| `npm test` in the sandbox | runs, and can read another account's sign-in file | runs, and the file is hidden |
| `npm test`, asking to leave the sandbox | runs outside | refused with the reason |
| `Read` of another account's sign-in file | asks | refused |
| `sqd account show <other>` in the sandbox | the sign-in | `cannot be checked from this session` |

On a terminal (2.1.358) the hook's "ask" shows Claude Code's own question with the reason: Yes runs the command, Esc does not.

What a hidden file looks like there: a character device of size 0 that `access` calls readable and `open` refuses. `Read(*.pem)` hides
no file in a subfolder from sandboxed commands; a rule with a whole path and `**` does.

Not checked: macOS, and auto mode, whose classifier a stand-in cannot play.

On 2027-01-02, for ADR 0089, on Linux, real Claude Code 2.1.293 and 2.1.358 with a stand-in for the model, in a workspace whose
profile allows `Bash(sqd sync *)`, a gate just added to the profile, and the command outside the sandbox. Both gave the same results:

| Tried | Before | With ADR 0089 |
| --- | --- | --- |
| Claude runs `sqd sync --yes` with `-p` | the gate is approved, nobody asked | refused, and Claude reads which change it was |
| The same on a terminal, answered with Esc, then with Yes | not tried | not approved, then approved; the question names the gate |
| `sqd sync --yes` with nothing to approve | runs | runs |

A command typed after `!` has `CLAUDECODE` and `CLAUDE_CODE_CHILD_SESSION` like one of Claude's, and no `PreToolUse` hook sees it (2.1.358).

Not checked: macOS, auto mode, and a real Codex session.

On 2027-01-02, for ADR 0090, on Linux, real Claude Code 2.1.293 and 2.1.358 with a stand-in for the model, a profile with the gate
`npm run --silent typecheck`, and `sqd sync`. Both gave the same results:

| `npm run typecheck` | Before | With ADR 0090 |
| --- | --- | --- |
| Fails, with new output each time | Claude goes back once; nobody is told | goes back three times, then the line, on the terminal and in `stream-json`; `sqd ps` says `failed` |
| Fails the same way each time | the same | goes back once, then the line |
| Passes | silent | silent; `sqd ps` says `passed` |
| Reads an SSH key, writes to home, a Git hook and `.claude/settings.json` | does all four | does none |

`TestBox_KeepsAHostileCheckIn` tries 19 ways out of the box; without it all 19 work.

Not checked: macOS, a system whose AppArmor refuses `bwrap`, checks of other languages than Go and a small npm script, and whether the
second and third round help a real model.

On 2027-01-02, for ADR 0086, on Linux, real Claude Code 2.1.293 and 2.1.358 with a stand-in for the server, two accounts with made-up
tokens and `pick = "least-used"`. Account one, the less used, got each answer in turn:

| The server answers | Before | With ADR 0086 |
| --- | --- | --- |
| 403, the organization has no plan | the next session starts on one again | `refused: plan ended or no seat`; the next one starts on two |
| An answer, after that | nothing to see | the mark is gone; one is picked again |
| 401, invalid token | the next session starts on one again | `refused: sign-in`; `sqd doctor` names the command |
| 429 with 10% used | limited until the reset | not marked |
| 429 with 99% used | limited until the reset | limited until the reset |

Not checked: a real account that is refused, the answers for a payment due and an account on hold, and macOS.

On 2027-01-02, for ADR 0091, on Ubuntu, in a new home with the startup files of `/etc/skel`, `claude` (a stand-in) in `~/.local/bin`, and
`sqd init --yes` with `SHELL=/bin/bash`. Which account `claude` ran on in the workspace's folder:

| | squadrn 0.10.0 | With ADR 0091 |
| --- | --- | --- |
| A terminal window (`bash -i`) | the workspace's | the workspace's |
| `bash -l`, as over SSH | `~/.claude` | the workspace's |
| A window in real tmux | `~/.claude` | the workspace's |
| squadrn deleted | `~/.claude`, in silence | stops and says so |

`sqd self uninstall` left both startup files as they were. Not checked: a real SSH session, macOS and Fedora.

## Not yet checked at v0.1.0

The spec asks for every item of "Việc cần xác minh" to run on Fedora and a Mac mini before
v0.1.0. The maintainer chose to release v0.1.0 without these, which are still open:

- **Fedora on a real machine.** A clean Ubuntu 24.04 container passed (above); Fedora,
  SELinux and `dnf` installs were not run.
- **Inside a live session.** The core plugin in `/context`, a hook blocking inside a session,
  and the gate running were checked by feeding hook input by hand, not in a session.
- **Codex with a signed-in account.** `codex` ran through the shim, but no Codex account was
  signed in, so `codex login status` through squadrn and Codex's keyring were not checked.

Report anything these turn up as a bug; a patch release will carry the fixes.

## Appendix: the report of `scripts/verify-assumptions.sh`

Run with `bash scripts/verify-assumptions.sh`, spending no tokens. Machine-specific paths are
replaced with placeholders such as `<tmp>` and `<nvm-node>`. The script's labels were
Vietnamese at the time and are translated here.

2026-12-05, Darwin x86_64, script verify-assumptions.sh.

| Check | Result | Summary |
|---|---|---|
| env | INFO | tool versions recorded |
| shell-credential-env | PASS | clean shell |
| claude-subcommand-parsing | INFO | subcommands that lose their meaning with leading flags: daemon attach logs stop kill rm respawn |
| claude-suffix-flags | INFO | see the table; 'unknown option' means the flags must go before the subcommand |
| claude-commands-list | FAIL | subcommands missing from the list: accept-program |
| claude-auth-status-fields | PASS | has an email field, so identity can be pinned from the JSON |
| anthropic-config-dir | PASS | Claude Code reads the profile from ANTHROPIC_CONFIG_DIR |
| daemon-per-config-dir | PASS | one supervisor per config folder |
| doctor-sandbox-glob | INFO | no glob warning on Darwin |
| doctor-unknown-key | INFO | doctor does not report unknown keys; squadrn checks key names itself |
| vscode-process-wrapper | PASS | the setting exists |
| codex-config-flag | PASS | -c is accepted in both positions |
| binary-path | INFO | os.Executable does not resolve links on Darwin; LookPath is still right |
| manual | MANUAL | 10 checks to do by hand |

### env

Machine details (no host name).

```text
os:      Darwin x86_64 (15.8.3)
shell:   /bin/zsh / bash 3.2.57(1)-release
claude:  ~/.local/bin/claude 2.1.337 (Claude Code)
codex:   <nvm-node>/bin/codex codex-cli 0.171.0
go:      go version go1.27.4 darwin/amd64
brew:    /usr/local
squadrn: ~/.local/bin/squadrn
```

**Result:** INFO — tool versions recorded

### shell-credential-env

Variables in the shell that choose the sign-in source (names only). Each one listed here would
override the account of every workspace if the shim did not unset it.

```text
(none)
```

**Result:** PASS — clean shell

### claude-subcommand-parsing

For each subcommand, compare two forms: `claude <sub> --help` and the leading-flag form
(`claude --settings f --setting-sources user <sub> --help`). A subcommand "keeps" its meaning
when the leading-flag form still prints its own Usage. Only `--help` is used, so no session
opens.

```text
sub          plain      prefixed
auth         own        own
plugin       own        own
plugins      own        own
mcp          own        own
doctor       own        own
update       own        own
upgrade      own        own
install      own        own
setup-token  own        own
agents       own        own
auto-mode    own        own
import       own        own
purge        own        own
gateway      own        own
ultrareview  own        own
daemon       own        TOPLEVEL
attach       own        TOPLEVEL
logs         own        TOPLEVEL
stop         own        TOPLEVEL
kill         own        TOPLEVEL
rm           own        TOPLEVEL
respawn      own        TOPLEVEL
```

**Result:** INFO — subcommands that lose their meaning with leading flags: daemon attach logs
stop kill rm respawn

### claude-suffix-flags

Flags placed AFTER read-only subcommands (auth status, plugin list, mcp list).

```text
auth status --settings f  =>  error: unknown option '--settings'
plugin list --settings f  =>  error: unknown option '--settings'
mcp list --settings f  =>  error: unknown option '--settings'
```

**Result:** INFO — see the table; 'unknown option' means the flags must go before the
subcommand

### claude-commands-list

The Commands section of `claude --help`, to compare with the list in
`internal/compat/agents.toml`.

```text
accept-program
agents
attach
auth
auto-mode
doctor
gateway
import
install
logs
mcp
plugin|plugins
purge
respawn
rm
setup-token
stop|kill
ultrareview
update|upgrade
```

**Result:** FAIL — subcommands missing from the list: accept-program

### claude-auth-status-fields

The field names of `claude auth status` (JSON) and the labels of `--text`, for each config
folder. Values are hidden, except authMethod and the email domain.

```text
### ~/.claude
loggedIn = false
authMethod = "none"
apiProvider = "firstParty"
analyticsDisabled = false
projectsDirectory = (set)
configDirectory = (set)
loginExpiresAt = (set)
consoleProfileSignInOffered = true
-- --text (labels only):
Login: (hidden)
Organization: (hidden)
Email: (hidden)
Not logged in. Run claude auth login to authenticate.
```

**Result:** PASS — has an email field, so identity can be pinned from the JSON

### anthropic-config-dir

The shared Anthropic config folder (profile names only; the credentials/ folder is not
opened), and the test: does Claude Code read the profile from ANTHROPIC_CONFIG_DIR.

```text
~/.config/anthropic does not exist
```

```text
no profile:    "loggedIn":false,"authMethod":"none",
fake profile:  "loggedIn":true,"authMethod":"oauth_token",
```

**Result:** PASS — Claude Code reads the profile from ANTHROPIC_CONFIG_DIR

### daemon-per-config-dir

`claude daemon status` with two throwaway config folders.

```text
  sock dir:     /tmp/cc-daemon-<uid>/<id-1>
  sock dir:     /tmp/cc-daemon-<uid>/<id-2>
                      --any           also stop a transient (non-service) daemon
                      --keep-workers  leave detached sessions running
```

**Result:** PASS — one supervisor per config folder

### doctor-sandbox-glob

`claude doctor` with settings that have the rule Read(.env*), the sandbox on and a key that
does not exist.

```text
```

**Result:** INFO — no glob warning on Darwin

**Result:** INFO — doctor does not report unknown keys; squadrn checks key names itself

### vscode-process-wrapper

Whether the Claude Code extension for VS Code has the setting claudeCode.claudeProcessWrapper
(from the extension's package.json), and the IDE lock folder (files counted, not read).

```text
~/.vscode/extensions/anthropic.claude-code-2.1.326-darwin-x64
"claudeCode.claudeProcessWrapper"
~/.claude/ide: 0 files
```

**Result:** PASS — the setting exists

### codex-config-flag

`codex -c key=value` before and after the subcommand (only `--help` and read-only commands),
and `codex login status` with an empty CODEX_HOME.

```text
login       prefix: Manage login                             | suffix: Manage login
logout      prefix: Remove stored authentication credentials | suffix: Remove stored authentication credentials
mcp         prefix: Manage external MCP servers for Codex    | suffix: Manage external MCP servers for Codex
plugin      prefix: Manage Codex plugins                     | suffix: Manage Codex plugins
features    prefix: Inspect feature flags                    | suffix: Inspect feature flags
completion  prefix: Generate shell completion scripts        | suffix: Generate shell completion scripts
update      prefix: Update Codex to the latest version       | suffix: Update Codex to the latest version
doctor      prefix: Diagnose local Codex installation, confi | suffix: Diagnose local Codex installation, confi
exec        prefix: Run Codex non-interactively              | suffix: Run Codex non-interactively
review      prefix: Run a code review non-interactively      | suffix: Run a code review non-interactively
resume      prefix: Resume a previous interactive session (p | suffix: Resume a previous interactive session (p
--- login status (empty CODEX_HOME):
Not logged in
exit=1
--- Commands:
agents
exec
review
login
logout
mcp
plugin
app-server
remote-control
app
completion
update
doctor
sandbox
debug
apply
working
resume
the
queue
archive
delete
migrate-rollouts
migrate-nfs-db
unarchive
fork
most
cloud
exec-server
features
help
```

**Result:** PASS — -c is accepted in both positions

### binary-path

Go's os.Executable and exec.LookPath compared through a Homebrew-style link
(Cellar/<version>), then an upgrade simulated. Needs Go; without it, only the link layout of
an installed Homebrew formula is recorded.

```text
os.Executable=<tmp>/p/bin/sqdv
exec.LookPath=<tmp>/gobin/p/bin/sqdv
after the upgrade: os.Executable still there: yes; LookPath still there: yes
```

**Result:** INFO — os.Executable does not resolve links on Darwin; LookPath is still right

### manual

Assumptions that need a real sign-in or an interactive session; check them by hand and record
the results in docs/verification.md.

```text
1. Pro plan: sign in to a Pro account, open /model, record the model list (the deep tier of the Pro plan).
2. Hooks in the VS Code integrated terminal: run claude through the shim, try a command guard-bash must block.
3. claudeMdExcludes: put a marker line in ~/.claude/CLAUDE.md, open a workspace, compare /context before and after sqd sync.
4. The sandbox with pnpm install and Docker on Fedora 44 and macOS Intel.
5. Codex keyring separated by CODEX_HOME: sign in to two CODEX_HOMEs, sign out of one, check codex login status in both.
6. processWrapper wrapping an agent view session dispatched with @<repo>; when the launcher exits 1, Claude Code shows the reason.
7. crossSessionInbound accept in --settings overrides refuse at the account layer.
8. advisorModel, effortLevel, CLAUDE_CODE_EXPERIMENTAL_CODE_MODE in --settings: check /status.
9. A real brew upgrade on a Mac mini: compare the hook path after the upgrade.
10. WIF: claude -p in a GitHub Actions job with ANTHROPIC_FEDERATION_RULE_ID and ANTHROPIC_IDENTITY_TOKEN_FILE.
```

**Result:** MANUAL — 10 checks to do by hand
