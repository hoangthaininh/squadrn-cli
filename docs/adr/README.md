# Architecture decision records

Why squadrn works the way it does, one decision per file, each with its context, the decision
and its consequences. A record that changes an earlier decision says so.

| No. | Decision |
| --- | --- |
| 0001 | [Write squadrn in Go and release it with GoReleaser](0001-go-and-goreleaser.md) |
| 0002 | [Load the core plugin through CLAUDE_CODE_PLUGIN_DIRS, not into account folders](0002-core-plugin-via-plugin-dirs.md) |
| 0003 | [Choose the account with a shim when the agent starts, not with .envrc](0003-shim-selects-account.md) |
| 0004 | [Store secrets only as references](0004-secrets-as-references.md) |
| 0005 | [Never read credentials and never broker sign-in](0005-no-credentials-no-sign-in-brokering.md) |
| 0006 | [Every write command plans, then applies](0006-plan-then-apply.md) |
| 0007 | [The profile holds data only; shared plugins go through the official marketplace](0007-profile-holds-data-only.md) |
| 0008 | [The profile is declarative and sync converges the machine to it](0008-declarative-profile-and-sync.md) |
| 0009 | [Use testscript for end-to-end CLI tests](0009-testscript-for-cli-tests.md) |
| 0010 | [Fill the gaps in the foundation's error catalog, prompts and directories](0010-foundation-ux-and-state-rules.md) |
| 0011 | [Harden the foundation's output, usage errors and prompts](0011-foundation-hardening.md) |
| 0012 | [Report file system failures with their own error codes](0012-io-failure-error-codes.md) |
| 0013 | [Profile validation rules and appending tables](0013-profile-validation-rules.md) |
| 0014 | [Align with the Claude Code and Codex docs, and finish the output contract](0014-docs-alignment-and-output-contract.md) |
| 0015 | [Shim and workspace: environment, failures and output](0015-shim-and-workspace.md) |
| 0016 | [Workspace isolation in a hook, and the subcommand rule, after real-machine checks](0016-real-machine-checks.md) |
| 0017 | [The workspace guard hook ships before the hooks milestone](0017-workspace-guard-hook-first.md) |
| 0018 | [The shim resolves again in another workspace](0018-shim-depth-across-workspaces.md) |
| 0019 | [Secrets: package layout, redaction, reference forms and the two commands](0019-secrets.md) |
| 0020 | [Adapters: where they live, what they receive, and samples that are whole files](0020-adapters.md) |
| 0021 | [Sync: what it keeps, what it regenerates, and what the manifest records](0021-sync.md) |
| 0022 | [Hooks: what guard-bash checks, how the gate picks and stops its command](0022-hooks.md) |
| 0023 | [Doctor: its own error codes, an info level, exit 3 on any problem](0023-doctor.md) |
| 0024 | [Management commands: account list and show, Console sign-in, workspace accounts, ide wrapper, profile status, signed pulls](0024-management-commands.md) |
| 0025 | [Release: Homebrew cask, unsigned snapshots, the uninstall command's flags and output](0025-release.md) |
| 0026 | [Docscheck: sections, recorded text and page lists, exit codes, subcommand drift](0026-docscheck.md) |
| 0027 | [User docs: generated command reference, help links, tier tables on account add](0027-user-docs-and-generated-reference.md) |
| 0028 | [Release notes from commits, CHANGELOG.md as a pointer, pre-releases for testing](0028-release-notes-and-pre-releases.md) |
| 0029 | [Security hardening of hooks, secrets, the profile and the environment](0029-security-hardening.md) |
| 0030 | [Profile flow: init never replaces a profile, the template is committed, pull tells divergence from rewrite](0030-profile-flow.md) |
| 0031 | [Command-line UX: hints that run, flag mistakes as usage errors, problems in JSON](0031-cli-ux.md) |
| 0032 | [Accept newer agent releases up to a ceiling](0032-agent-version-ceiling.md) |
| 0033 | [Installing while only pre-releases exist, a signed install.sh, the cask after publishing](0033-install-and-release.md) |
| 0034 | [GitHub workflows: one gate check, lint once, release preflight and provenance](0034-github-workflows.md) |
| 0035 | [The commit-message skill follows the repository's convention](0035-commit-message-follows-the-repository.md) |
| 0036 | [Guard and session hardening](0036-guard-and-session-hardening.md) |
| 0037 | [Agents and hooks run on an approved snapshot of the profile](0037-approved-profile-snapshot.md) |
| 0038 | [Command-line UX, round two: runnable hints, completion, sharper doctor](0038-cli-ux-round-two.md) |
| 0039 | [Flexible account use: usage readings, account pools, user-triggered switching](0039-flexible-account-use.md) |
| 0040 | [CI runs what a change needs, with a cache only main writes](0040-ci-runs-what-a-change-needs.md) |
| 0042 | [CLI UX round three: consistent suggestions, readable doctor, neon brand color](0042-cli-ux-round-three.md) |
| 0043 | [A session finds squadrn's folders through its account](0043-session-finds-dirs-through-account.md) |
| 0044 | [A short first run and a tidier command surface](0044-short-first-run.md) |
| 0045 | [The plan and the accounts, as a real machine shows them](0045-plan-and-accounts-from-real-use.md) |
| 0046 | [When an account hits its limit, and picking the least used account](0046-limit-handoff-and-least-used-pick.md) |
| 0047 | [Tracking sessions, and `sqd ps`](0047-session-tracking-and-sqd-ps.md) |
| 0048 | [A bug report from `sqd doctor --report`](0048-doctor-report.md) |
| 0049 | [`sqd use --continue --pick`, and `sqd help --json`](0049-continue-pick-and-help-json.md) |
| 0050 | [`sqd doctor` notes a company LLM gateway sign-in](0050-doctor-notes-gateway-sign-in.md) |
| 0051 | [Raise the tested agent range daily with automated checks](0051-daily-agent-compat-check.md) |
| 0052 | [Two release channels: latest and stable](0052-latest-and-stable-channels.md) |
| 0053 | [Resume on another account as a fork](0053-resume-on-another-account-as-a-fork.md) |
| 0054 | [A profile kept only on this machine needs no commit](0054-local-profile-needs-no-commit.md) |
| 0055 | [Doctor does not check PATH inside a shim session](0055-doctor-shim-check-inside-session.md) |
| 0058 | [sync shows what changed in a local profile's AGENTS.md](0058-sync-shows-instruction-changes.md) |
| 0059 | [The installer does not go back by itself, and sqd version names both channels](0059-installer-never-downgrades.md) |
| 0060 | [Warn about the advisor before Claude Code turns it off](0060-warn-about-the-advisor.md) |
| 0061 | [Claude Code commands its help leaves out: Remote Control and the self-hosted ones](0061-commands-help-leaves-out.md) |
| 0062 | [A release can go to the stable channel early, by hand](0062-early-promotion-to-stable.md) |
| 0063 | [One rule says which account to use next](0063-one-rule-to-pick-an-account.md) |
| 0064 | [account show and account list --status say how an account is signed in](0064-show-how-accounts-are-signed-in.md) |
| 0065 | [account remove and workspace remove](0065-remove-an-account-or-a-workspace.md) |
| 0066 | [A workflow runs only when it has something to do](0066-workflows-run-only-with-a-purpose.md) |
| 0067 | [Each stage of CI runs only its own checks](0067-each-stage-runs-its-own-checks.md) |
| 0068 | [The Codex ceiling follows the tested version](0068-the-codex-ceiling-follows-the-tested-version.md) |
| 0069 | [Warn before the stable channel refuses a new agent release](0069-warn-before-stable-refuses-an-agent.md) |
| 0070 | [profile pull goes on to sync](0070-profile-pull-goes-on-to-sync.md) |
| 0071 | [sync owns its keys of Codex's config.toml, not the file](0071-sync-owns-its-keys-of-codex-config.md) |
| 0072 | [guard-bash in Codex, once the user has reviewed it](0072-guard-bash-in-codex.md) |
| 0073 | [sqd ps lists Codex sessions](0073-sqd-ps-lists-codex-sessions.md) |
| 0074 | [doctor tries Claude Code's Linux sandbox](0074-doctor-tries-the-sandbox.md) |
| 0075 | [guard-bash: fewer false alarms, and what it missed](0075-guard-bash-balance.md) |
| 0076 | [An account may use one's own setup](0076-an-account-with-ones-own-setup.md) |
| 0077 | [Files that are gone, guesses, and shells inside a session](0077-gone-files-guesses-and-shells-in-a-session.md) |
| 0078 | [A Claude account may sign in with a token from setup-token](0078-oauth-token-accounts.md) |
| 0079 | [Use the Claude Code that is already set up](0079-use-the-claude-already-here.md) |
| 0080 | [A workspace may lower its safety rules](0080-safety-levels.md) |
| 0081 | [Talk about the agents on this machine](0081-the-agents-on-this-machine.md) |
| 0082 | [Find the sessions of other accounts](0082-find-the-sessions-of-other-accounts.md) |
| 0083 | [Start a session with a name, and no team of roles](0083-start-a-named-session.md) |
| 0084 | [The account list says whose each account is](0084-account-list-says-whose.md) |
| 0085 | [Ask whose a token is](0085-ask-whose-a-token-is.md) |
| 0086 | [Accounts that Claude Code refuses are not offered](0086-accounts-claude-code-refuses-are-not-offered.md) |
| 0087 | [Every session starts with its rules](0087-every-session-starts-with-its-rules.md) |
| 0088 | [What is allowed is allowed in the sandbox](0088-what-is-allowed-is-allowed-in-the-sandbox.md) |
| 0089 | [An approval shows what it approves, to a person](0089-an-approval-shows-what-it-approves.md) |
| 0090 | [A gate that checks again, tells you, and runs in a box](0090-a-gate-that-checks-again-tells-you-and-runs-in-a-box.md) |
| 0091 | [`claude` never goes around squadrn in silence](0091-claude-never-goes-around-squadrn-in-silence.md) |
| 0057 | [A session stays `working` until its turn really ends](0057-session-state-within-a-turn.md) |
| 0056 | [guard-bash checks everything before a syntax error, and hidden files of home](0056-guard-checks-up-to-the-error.md) |
| 0041 | [Tab completion that reaches every user and every argument, grouped help](0041-tab-completion-everywhere.md) |
