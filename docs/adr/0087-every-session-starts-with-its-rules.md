# 0087. Every session starts with its workspace's rules

## Context

INV-10 says that every Claude Code process in a workspace's folder runs with the settings of that workspace. Four ways of
starting `claude` break it without a word, and a fifth lets the environment pick another provider.

| # | Start | What happens today |
| --- | --- | --- |
| 1 | `claude --settings mine.json` | Claude Code keeps only the last `--settings`, so the workspace's file is dropped |
| 2 | `claude` typed in a session, or in a shell opened from one | The shim steps aside: no workspace file, and without a terminal no `--setting-sources user` |
| 3 | `claude -p …` with its output on a terminal, in a repository nobody trusted | The repository's hooks and `env` are used. Its `ANTHROPIC_BASE_URL` received the token of the account |
| 4 | `claude` in a session opened two upgrades ago | The plugin folder it inherits is deleted, so its guard and gate do not load |
| 5 | `CLAUDE_CODE_USE_ANTHROPIC_AWS`, `CLAUDE_CODE_USE_MANTLE` or `CLAUDE_CODE_USE_ANTHROPIC_GOOGLE_CLOUD` is set | The session runs on that provider instead of the account |

Where an account also serves a workspace with lower `safety`, 1 and 2 lose more than convenience: the sandbox and the
permission rules of the stricter workspace are only in the dropped file (ADR 0080).

The third is documented: `claude -p` "runs the hooks in a project's `.claude/settings.json` […] even in a folder you've never
trusted" ([Headless](https://code.claude.com/docs/en/headless.md)), and the advice is `--setting-sources user`
([Permissions](https://code.claude.com/docs/en/permissions.md), "What runs before you trust a folder"). squadrn does that only
when the output is not a terminal.

Tried on 2027-01-02, Claude Code 2.1.293 and 2.1.352 on Linux, with a stand-in for the model:

| Tried | Result |
| --- | --- |
| Two `--settings`, both orders | the last one counts, the other is gone, in both versions |
| One file with both merged | the workspace's keys and the user's are in the request |
| Merged settings in a file without a name, as `/dev/fd/3` | works, but a session started with `--bg` then fails |
| The same through a pipe | refused: "Not a regular file" |
| A `--settings` file that is not JSON | the session starts, with no settings at all |
| `-p --setting-sources user` | the repository's hooks do not run, and its `CLAUDE.md` and skills are not loaded |
| `--setting-sources user --setting-sources user,project` | the last one counts, so what the user types wins |

## Decision

### 1. Your `--settings` is added to the workspace's, not put in its place

- The shim reads the file or JSON given with `--settings`, in any of its forms, and hands Claude Code one file with both.
- **Your value wins**, and lists are joined, except for what makes the workspace's rules: `sandbox`, `permissions.deny`,
  `permissions.disableBypassPermissionsMode`, `disableAllHooks`, `processWrapper`, `claudeMdExcludes`, `crossSessionInbound`,
  `isolatePeerMachines` and `disableDeepLinkRegistration`. There the workspace's value stays and its lists can only grow. When that changes something you gave,
  one line on a terminal says so: `The rules of workspace acme stay as they are: sandbox.enabled.`
- **A file that picks another identity is refused**, as the account is the workspace's: `apiKeyHelper`, or an `env` with one of
  the variables of part 4. New error `launch.settings_identity`, exit 2.
- The merged file is in squadrn's state folder, for you only (0600). Other values of its `env` are passed in the environment and
  not written, so that no secret is copied (INV-6). `sqd sync` deletes files not used for 30 days. Nothing is written when there
  is no `--settings`.
- **Settings that cannot be read stop the start,** with the new error `launch.settings_unreadable`, exit 2. Claude Code itself
  starts with a file that is not JSON, and then without any settings.

### 2. A `claude` started inside a session gets the rules too

It keeps the account of its session, as today (ADR 0018), and gets the workspace's file and the plugin folder of the squadrn
that runs, also when the inherited one is gone. The launcher corrects the plugin folder in the same way.

### 3. `claude -p` does not run what a repository brings

The shim adds `--setting-sources user` whenever there is `-p` or `--print`, on a terminal or not, inside a session or not. Your
own `--setting-sources` comes later and wins.

This also leaves out the repository's `CLAUDE.md` and skills, which is wrong for repositories of your own. So a workspace can
say that its repositories are trusted:

```toml
[workspace.acme.agent]
trust_repos = true   # claude -p loads the settings, CLAUDE.md, hooks and MCP servers of repositories here
```

Without the key nothing of a repository is loaded in a script, as now. `sqd sync` names the key when it is turned on, with what
it allows. Interactive sessions do not change: there Claude Code asks for trust itself.

### 4. The environment does not pick another identity

The shim also removes, for every Claude account:

- `CLAUDE_CODE_USE_ANTHROPIC_AWS`, `CLAUDE_CODE_USE_MANTLE`, `CLAUDE_CODE_USE_ANTHROPIC_GOOGLE_CLOUD`;
- `CLAUDE_CODE_OAUTH_REFRESH_TOKEN`, `CLAUDE_CODE_OAUTH_SCOPES`, `CLAUDE_CODE_PROCESS_WRAPPER`.

For `subscription` and `oauth-token` accounts it removes `ANTHROPIC_BASE_URL` and `ANTHROPIC_CUSTOM_HEADERS` too: the first sends
the account's token to another server, the second can replace it. Who reaches Claude through a company gateway sets them in the
`env` of the account's own `settings.json`, which sync leaves alone. Proxy and certificate variables stay. `sqd which` lists all
of them, and `sqd doctor` says when one is set in the shell.

### How it is built and checked

- `Resolve` in the shim becomes three steps with a test table each: the account, the environment, the arguments. Every way to
  start goes through the last one, so none can skip the rules.
- The daily compatibility run gets checks without a model for the order of `--settings`, each variable above and
  `--setting-sources`, so a change in Claude Code shows the day it ships. It also looks for provider switches in the binary that
  squadrn does not know: a new one is how part 4 came to be missed. docscheck tracks the section on untrusted folders.
- The five starts above were repeated with real Claude Code 2.1.293, 2.1.352 and 2.1.358 on 2027-01-02. All five failed with squadrn
  0.10.0 and hold with this change ([verification](../verification.md)).

## Consequences

- INV-10 holds for every `claude` found on `PATH`, and a tool that passes `--settings`, as session managers do, keeps working.
- **`claude -p` on a terminal stops loading the `CLAUDE.md` and hooks of your repository** until you set `trust_repos`. The
  changelog lists it as a breaking change.
- **A gateway set in the shell stops working** for accounts that sign in with a subscription or a token, until it is in the
  account's settings. Also breaking.
- squadrn before this version refuses a profile with `trust_repos`, so turn it on once every machine has it.
- The `env` of your own settings is in the environment now, so an `env` of the account's or a trusted repository's settings that
  names the same variable wins over it.
- A start without `--settings` costs the same as before. One with it reads, merges and writes one small file.
- Not covered: the real `claude` started by its path, and a VS Code extension, which has its own question about trust.

## Rejected

- **The workspace's file last, without merging.** The user's settings would be dropped instead, just as silently.
- **Merged settings on the command line.** Every user of the machine can read them there.
- **A file without a name.** Nothing stays on disk, but sessions in the background cannot read it again and fail.
- **Refusing `--settings`.** Tools that start Claude Code pass it for their own hooks.
- **Loading repository settings where Claude Code has the folder marked as trusted.** That is in `.claude.json`, which can also
  hold a key, and squadrn does not open files with credentials.
- **Keeping `claude -p` as it is, with a warning.** By the time it is read, the token is sent.

## Status

Accepted. Changes part of ADR 0015, ADR 0018 and ADR 0080.
