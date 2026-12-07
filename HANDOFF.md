# Handoff: adapters

## Goal
Build the adapters milestone of the spec: `compat` with version ranges, model aliases,
settings keys and `toolchains.toml`; the two core skills; `Detect`, `Plan`, `Login` and
`Status` for the Claude Code and Codex adapters; `sqd version` with the tested ranges, the
update command per install method and `--json`. Next milestone: sync.

## Allowed files
internal/{agent,agent/claude,agent/codex,agent/agenttest,assets,compat,profile,workspace,msg}/**,
internal/cli/{version,version_test,root}.go, cmd/squadrn/main_test.go,
testdata/script/{version_prints_line_and_range,help_layout}.txtar, docs/spec.md,
docs/adr/0020-adapters.md, HANDOFF.md.

## Decisions and reasons
Approved by the owner on 2026-12-07, recorded in ADR 0020 (observable):
- `workspace.Machine.Adapters()` replaces `agent.All()`: `agent` cannot import its own
  subpackages, and the adapters need inputs to be built.
- `agent.Host{Home, Binary, Instructions, Environ, Find}` is passed to the constructors, so
  `Plan(a, p)` keeps its signature and stays pure; the shim leaves it empty.
- Every config sample in the spec is a whole file. The tests read the sample profile and
  the samples from `docs/spec.md`, and compare byte for byte: Codex config, review profile,
  explorer; the workspace layer of `acme`; `Explore.md`. The account's `settings.json` keys
  are compared as JSON values, since sync merges them into the user's file.
- `Explore.md`: `name: Explore`, the fast tier, `effort: low`,
  `disallowedTools: Edit, Write, NotebookEdit`.
- Without `[tier.codex]`, no model line is written.
- Install method: `homebrew` (Cellar/squadrn/), `installer` (ldflags version), `source`
  (no ldflags; no update line).
- Dependency rule: adapters use `agent`, `profile`, `secret`, `state`, `compat`, `msg`,
  `xdg`; `profile` uses `compat`.

Decided and recorded (no observable change):
- `Plan` returns only `create` changes: one per JSON key, one per list element
  (`permissions.deny[]`); sync decides create, modify or delete against the manifest.
- The workspace layer is planned by the Claude adapter, from the account the workspace
  uses, so each file has one owner.
- Machine-wide writes (`core/<version>`, `~/.agents/skills/squadrn-*`) belong to sync's
  machine plan, not to an account's plan.
- `agent.Apply` holds the environment logic; `workspace.Apply` calls it, keeping the
  contract. The shared runner `Host.Locate/Detect/Probe/Interact` bounds a probe to ten
  seconds and 1 MiB of stdout, with stderr discarded and stdin empty.
- `oauth_token` maps to `wif` for a `wif` account and to `subscription` otherwise; both a
  setup-token and WIF variables report it on 2.1.337.
- Codex Status reads only the start of the first line of `codex login status`, which goes to
  stderr (`Host.ProbeStderr`); the rest can name part of a key.
- `Detect` keeps a pre-release suffix (`0.174.0-alpha.2`) so the range check rejects it;
  `installMethod` checks the Cellar before ldflags; a cancelled `Interact` returns the
  context's error.
- Update commands are constants in `cli/version.go`, not catalog texts: they are commands,
  and the installer line is longer than the catalog's 100-column rule.
- `processWrapper` becomes a JSON array inside the string when the binary path holds a
  space, quote or backslash; `apiKeyHelper` shell-quotes the path and account only when
  needed.
- `agenttest` is a test-only package shared by both adapters' tests: spec samples, fake
  agents.
- The Codex `install_url` and version range: 0.171.0 to 0.174.0, the releases checked on a
  machine; Claude Code 2.1.293 (spec) to 2.1.337.

## Done and not done
Done: everything in the milestone row; both skills; the `hooks.json` template is unchanged
(rendered by the shim since ADR 0017, only `UserPromptSubmit` until the hooks milestone).
Not done, by design: applying JSON-key and link changes (sync); `Logout` and the email and
organization in `AuthStatus` (management commands); `~/.agents/skills` (sync).

## Verification
- `make check` (darwin/amd64): `0 issues.`, `No vulnerabilities found.`, every package `ok`.
- `make cover`: secret 98.5%, profile 98.0%, shim 92.1%, hook 100.0%, state 89.0%, xdg
  96.9%, total 94.9%. Outside the gate: agent/claude 96.5%, agent/codex 96.2%, compat
  95.3%, agent 75.6%.
- `TestAssets_IncludesPluginManifest`, `TestAssets_ExcludesEvals`,
  `TestAssets_SkillsMatchTheSpec`, `TestAssets_HandoffTemplateHasSixSections`,
  `TestAssets_CommitMessageHasThreeExamples`: pass.
- `TestPlan_AccountSettingsMatchTheSpec`, `TestPlan_WorkspaceLayerMatchesTheSpec`,
  `TestPlan_ExploreMatchesTheSpec` (claude) and `TestPlan_MatchesTheSpecSamples` (codex):
  pass, against the blocks in `docs/spec.md`.
- `version_prints_line_and_range.txtar` checks the text and the `--json` data;
  `TestVersion_PrintsLdflagsValues` builds with ldflags and checks the installer line, then
  the brew line through a link into a `Cellar/squadrn/` folder.
- Real binaries, temporary config dirs, fake keys, no credentials read, no tokens spent:
  `claude --version` = `2.1.337 (Claude Code)`; `claude auth status` JSON and exit codes
  for none, api_key, api_key_helper and oauth_token; `codex --version` =
  `codex-cli 0.171.0`; `codex login status` for none and an API key;
  `codex login --with-api-key` reading stdin.
- Docs checked: Claude Code settings reference (seven managed keys and their values),
  skills and subagents frontmatter, CLI reference (`authMethod` values); Codex profiles and
  custom agents.

- `/code-review high`: ten findings. Fixed: Codex status read from stderr (a real bug,
  confirmed on codex-cli 0.171.0: stdout is empty; the fake printed to stdout), pre-release
  versions, Cellar before ldflags, cancellation in `Interact`, nil `Terminal.Out`, empty
  Explore model, a test that could panic. Not changed: adapter errors without catalog codes
  (no caller shows them yet; sync, doctor and account login map them), update commands kept
  as constants (decision above), the Windows symlink in a test (Windows is not a target).
- `Status` against the real codex 0.171.0, temporary CODEX_HOME and fake key: not signed in,
  then `{LoggedIn:true Method:api-key}`.

## To check on a real machine (adapters)
- `authMethod` of an interactive `claude auth login` (docs say `claude.ai`) and the
  `codex login status` line of a WIF account.
- Claude Code loading `Explore.md` from `$CLAUDE_CONFIG_DIR/agents/` over the built-in,
  seen in `/tasks` (needs a session).
- Codex reading `review.config.toml` with `--profile review` on 0.171.0.

## Risks for review
- Samples in the spec are now test fixtures: editing a sample without the code, or the
  reverse, fails the build on purpose.
- `oauth_token` cannot tell a setup-token from WIF; doctor will trust the declared auth.
- Install method relies on the Homebrew Cellar layout and on release builds carrying
  ldflags.

## Carried over from secrets: to check on a real machine
- 1Password: `op read` on a signed-in account, and an `op` that needs sign-in fails with a
  reason, not a hang (30 s cap).
- A Keychain item whose access list does not include `security`: the macOS prompt appears
  once per shared reference.
- `apiKeyHelper` through the absolute path that sync will write.

## Carried over from secrets: risks for review
- A profile with a reference the new forms reject now fails to load with
  `profile.invalid`, where before it failed only when the secret was needed.
- `secret-resolve` refuses anything but a pipe or socket; an `apiKeyHelper` runner that
  hands a file or a pty would break. Claude Code 2.1.337 uses a pipe.
- The `Run:` line of a `secret-resolve` usage error points at
  `sqd internal secret-resolve --help`, a hidden command.

## Carried over from shim and workspace: to check on a real machine
- `guard-workspace` in a session dispatched with `@<repo>` from the agent view screen.
- Whether a real Claude self-update works from a squadrn account folder (`claude doctor`
  reports `install method: unknown` there); needs a signed-in account.
- A nested agent that the workspace does not allow (codex started from a Claude session in a
  Claude-only workspace) runs with the default account, because the depth variable is set.
- `ANTHROPIC_CONFIG_DIR` is honored by Claude Code (already in the spec's list).
- `CLAUDE_CODE_PLUGIN_DIRS` with two folders on the minimum version, once the adapter
  milestone sets the version range (2.1.337 checked).
- `processWrapper` pointing at `squadrn internal launch` (written by sync, next milestone).
- `unshare -n` needs `sudo` on Ubuntu 24.04 runners; the job uses it.

## Carried over: open from the self-review (spec behavior; propose before changing)
- Unpack does not repair a damaged `core/<version>` (folder present without `plugins`, or
  `plugins` without `squadrn-core`), and crashed `.sqd-unpack-*` folders stay; sync can
  clean both.

## Carried over: risks for review
- The shim stops on a broken profile in every workspace and outside them; a typo in the
  profile blocks `claude` until fixed or `SQUADRN_DISABLE=1`.
- Benchmarks on shared CI runners are noisy; the gate needs significance and +20%.
- `workspace_path_case_and_symlink.txtar` checks another spelling only on macOS.
