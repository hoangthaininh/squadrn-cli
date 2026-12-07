# Handoff: sync

## Goal
Build the sync milestone of the spec: merge the adapters' plans, the workspace layers,
cleanup by manifest, the Apply order, the merge of `settings.json` keys, the shim links,
`--dry-run`, the process lock. Next milestone: hooks.

## Allowed files
internal/state/**, internal/cli/{sync,sync_plan,sync_test,root}.go, internal/shim/unpack.go,
internal/agent/codex/plan.go, internal/ui/{plan,printer,printer_test}.go,
internal/msg/catalog.go, cmd/squadrn/main_test.go, testdata/script/{sync_*,help_layout}.txtar,
docs/spec.md, docs/adr/0021-sync.md, HANDOFF.md.

## Decisions and reasons
Approved by the owner on 2026-12-07, recorded in ADR 0021 (observable):
- A file sync writes whole and the user edited is regenerated, with a backup and
  `apply.replaced`. Codex `config.toml` is `Preserve`: kept, with `apply.kept`, since Codex
  may write trust and notice state into it.
- `settings.json` gets only key entries in the manifest, all `created`. The element key is
  `path["<canonical JSON>"]`. Keys the user set, changed or removed are kept, with
  `apply.kept_key`; a user value equal to squadrn's is not taken over.
- When sync writes `settings.json` it sorts keys and indents by two; a file sync changes
  no key in is not touched. Invalid JSON stops with `config.invalid` before any write.
- JSON `data`: `changes` (account `null` for machine changes), `applied` (a count), `kept`.
  Answering no prints `Cancelled; nothing was changed.` and exits 0.
- `--json`, `-q/--quiet`, `-w/--workspace name` (account changes and cleanup of that
  workspace; machine changes still apply). Help text shortened to fit 80 columns.
- Shim links, `core/` and the help cache are `Do` changes outside the manifest and the
  journal; the `ide` link goes through the manifest. Core is one folder rename; versions
  older than the previous one are removed by listing `core/`.
- Not-installed agents skip the version check. The core skills go to
  `~/.agents/skills/squadrn-<name>/` when the profile has a Codex account.
- Cleanup only touches entries under accounts/, workspaces/ and `~/.agents/skills/squadrn-*`.

Decided and recorded (no observable change):
- `state.Reconcile(desired, manifest, scope)` holds every rule that compares the wish with
  the disk; adapters keep returning only creates, and `cli` builds the machine part.
  `cli` already uses every package, so no package boundary changed. The core plugin
  renderer is exported from `shim` (`PluginFiles`, `WriteCore`), and `unpack` uses it too.
- The keys of one file fold into a single whole-file change carrying `Keys`; the journal
  carries the keys, and `record` writes key entries instead of a file entry, with no
  backup. So journal and Recover still work on whole files.
- Reconcile drops entries for files and keys already gone; sync saves the manifest even
  when the plan is empty, if that changed it (not in a dry run).
- Recover, on a conflict for a key change, records each key the file still holds as
  written (the agent may rewrite the file after the crash).
- `record` drops a `modified` entry when the file is restored to its before-hash, so a
  restored file leaves the manifest and the next plan is empty.
- Links: `state.Link` (temporary link, rename, fsync of the folder); `hashFile` hashes a
  link's target; a backup of a link is a link; `removeTemps` also removes temporary links.
- `Apply` takes `ApplyOptions.Done` and returns `ErrInterrupted` at a step boundary; sync
  maps it to exit 130. `Do` changes run in plan order, never in the journal.
- The plan is sorted by Apply rank, then path; the display groups by account.
- The help-cache parser takes names only at the first entry's column and splits
  `a|b` aliases.
- The lock is skipped in a dry run, which must not create the state folder.

## Done and not done
Done: everything in the sync row; the ten named scripts, plus
`sync_untested_agent_needs_force.txtar`.
Not done, by design: `self uninstall` (M10), which will reuse the manifest's key entries;
`doctor` checks for kept safety keys (M8).

## Verification
- `make check` (darwin/amd64): `0 issues.`, `No vulnerabilities found.`, every package `ok`.
- Scripts: `sync_dry_run` (no state folder, INV-4 twice and reordered profile, JSON),
  `sync_apply` (exit 2 without terminal, 22 changes, contents, links, manifest key entries,
  shim runs, JSON), `sync_idempotent` (INV-3), `sync_keeps_user_settings_keys`,
  `sync_cleans_removed_account_artifacts`, `sync_locked`, `sync_uses_stable_binary_path`
  (a link dir first on PATH ends up in processWrapper, hooks.json and the shim links),
  `sync_caches_agent_commands`, `sync_recovers_from_journal` (finish and conflict),
  `sync_writes_workspace_settings` (model, safety keys, ListAgents, regenerate with backup),
  `sync_untested_agent_needs_force`.
- Go tests: key rules, generated and preserved files, cleanup (delete, restore, scope),
  links, `Do` order, interruption; INV-5 undo; INV-7 crash at each point of a sync-shaped
  plan, then Recover and an empty replan; keys surviving a rewrite after the crash; core
  prune and replace; `--help` parsing; version check.
- `/code-review high`: seven findings, all fixed, each with a test where one is possible:
  - a managed key already gone stayed in the manifest, so a later wish for it was reported
    as the user's;
  - one failed `--help` wiped the other agent's cached list (the cache now merges);
  - `Do` changes did not count as writes, so a cancel could say nothing changed;
  - a failed core rename deleted the plugin it had moved aside (it is now put back, and a
    shim that unpacked in the gap counts as done);
  - `os.Executable` errors and a non-absolute binary are refused;
  - merged-key files no longer leave backups nothing points to;
  - JSON reasons of `config.invalid` and core write errors go through the catalog.
  The core-rename race and the `os.Executable` failure have no test: neither can be
  triggered from a test without fault hooks in `shim`.
- Codex cross-review (`codex exec -s read-only`, effort high) of da836f4: two findings,
  both fixed:
  - high: a save to `settings.json` while the user read the plan was overwritten by the
    stale merged document. Reconcile now records the hash it planned from
    (`Change.Planned`, `Change.Before`), and Apply refuses a changed path with
    `state.file_changed`. Tested by `TestApply_RefusesAPathChangedSinceThePlan`.
  - medium: when a shim unpacked another plugin into the gap of a core replacement, it
    counted as done. `WriteCore` now checks the folder (`shim.CoreHolds`) and replaces it
    once more, else fails.
- Real binaries, temporary config folders, network denied with `sandbox-exec`, no
  credentials read, no tokens spent: `claude --help` (2.1.337) and `codex --help`
  (0.171.0) exit 0; the parser reads their real Commands sections correctly.

## To check on a real machine (sync)
- Does Codex 0.171+ write `config.toml` itself (trust prompt, notices)? If not, decision 2
  of ADR 0021 can turn into regeneration.
- A real session through the `processWrapper` and `apiKeyHelper` paths sync writes.
- Claude Code reading a `settings.json` rewritten with sorted keys, and `/config` writing
  next to squadrn's keys without dropping them.
- `sync` after `brew upgrade`: the previous version's `core/` kept, older ones removed.

## Risks for review
- `sync_locked.txtar` waits the full 10 s of the lock.
- Removing the last squadrn element of a list removes the list, and an object left empty
  goes too, even one the user had created empty.
- A Preserve file never updates after the agent edits it; the warning repeats every run.
- A user-set `processWrapper` disables INV-10's launcher for that account; sync only warns.

## Carried over from adapters: to check on a real machine
- `authMethod` of an interactive `claude auth login` (docs say `claude.ai`) and the
  `codex login status` line of a WIF account.
- Claude Code loading `Explore.md` from `$CLAUDE_CONFIG_DIR/agents/` over the built-in,
  seen in `/tasks` (needs a session).
- Codex reading `review.config.toml` with `--profile review` on 0.171.0.

## Carried over from adapters: risks for review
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
- `processWrapper` pointing at `squadrn internal launch`, now written by sync: a real
  session through it.
- `unshare -n` needs `sudo` on Ubuntu 24.04 runners; the job uses it.

## Carried over: open from the self-review (spec behavior; propose before changing)
- Sync now replaces a damaged `core/<version>` (any file missing, extra or different).
  Crashed `.sqd-unpack-*` folders still stay: sync does not remove them, since a shim may
  be unpacking into one at that moment.

## Carried over: risks for review
- The shim stops on a broken profile in every workspace and outside them; a typo in the
  profile blocks `claude` until fixed or `SQUADRN_DISABLE=1`.
- Benchmarks on shared CI runners are noisy; the gate needs significance and +20%.
- `workspace_path_case_and_symlink.txtar` checks another spelling only on macOS.
