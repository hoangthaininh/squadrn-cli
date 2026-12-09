# 0023. Doctor: its own error codes, an info level, exit 3 on any problem

## Context

The spec lists what `sqd doctor` checks (sections "Kiểm chứng" of both adapters, "Shim",
"Hành vi hệ thống") and shows one sample of its output, but the error catalog has no code
for most of those problems. Building the command also raised questions the spec leaves
open:

- **Problems with no code.** A shim that is not first on PATH, a credential variable left
  in the shell, an active Anthropic profile, user instructions missing from
  `claudeMdExcludes`, a `sqd` that is another program, a signed-out account, hooks that run
  another binary, an unusable launcher, a Claude Code too old for a workspace feature,
  missing WIF variables, and an agent that never answers.
- **Lines that are neither a warning nor a failure.** The spec asks for a line "mức info"
  when the organization differs from the workspace's `client`. `Check.Level` in the code
  contract lists only `ok | warn | fail`.
- **Exit status and `ok` for warnings.** The spec says exit 3 means "Kiểm tra phát hiện
  vấn đề" without saying whether a warning is a problem.
- **Secrets.** "Kiểm bí mật" could mean resolving each secret, which decrypts it: with pass
  that asks for the GPG passphrase, with 1Password for a biometric prompt.
- **Facts from the current Claude Code docs** ([CLI reference](https://code.claude.com/docs/en/cli-reference.md),
  `claude auth status`):
  - `configDirectory` (v2.1.268 and later) says which folder the CLI actually reads.
  - `loginExpiresAt` (v2.1.318 and later) is the end of a stored login, or null.
- **Leftovers.** Rows 2 and 5 of review round 4 in the spec still describe `.envrc` checks,
  which ADR-0003 made moot: squadrn writes no `.envrc`.
- **Managed settings.** The spec asks doctor to report managed settings that turn off plugin
  folders. Reading the managed settings files would duplicate Claude Code's precedence
  rules.

## Decision

- **Fifteen new codes, all exit 3:**
  - `state.pending`, `shim.not_first`, `env.credential_override`, `auth.shared_profile`;
  - `instructions.not_excluded`, `install.name_conflict`;
  - `auth.signed_out`, `auth.wrong_config_dir`, `auth.expiring`;
  - `plugin.not_loaded`, `hook.binary_invalid`, `launch.wrapper_invalid`;
  - `agent.version_too_old`, `auth.wif_incomplete`, `agent.timeout`.

  A separate code per problem keeps each `Run:` line exact and gives scripts a stable key.
  Existing codes are reused where they fit: `dependency.missing`, `auth.mismatch`,
  `auth.identity_mismatch`, `secret.unresolved`, `workspace.not_synced`, `config.invalid`,
  `state.invalid`, `state.core_missing` and `agent.version_untested`.
- **Four levels.** `info` joins `ok`, `warn` and `fail`, in text and in JSON. An info line
  is never a problem. The Linux sandbox glob warning that `claude doctor` prints becomes an
  info line too: it is a known limit that `guard-bash` covers, not something to fix.
- **Exit 3 on any warning or failure.** `errors` holds every warning and failure, so `ok` is
  false exactly when the exit status is 3. A script that only cares about failures reads
  `data.checks[].level`.
- **Secrets are checked for presence, never resolved.**
  - `pass:` checks that `<store>/<path>.gpg` exists.
  - `keychain:` runs `security find-generic-password` without `-w`.
  - `env:` checks that the variable is not empty.
  - `op:` prints an info line pointing at `sqd secret check`, which resolves it.

  doctor stays quiet and fast, and never holds a secret value.
- **Two more checks from `auth status`:**
  - `configDirectory` must be the account's folder (`auth.wrong_config_dir`).
  - `loginExpiresAt` under 7 days ahead warns `auth.expiring`.

  Older versions omit both fields, and then neither check runs.
- **Managed settings are detected by their effect.** When `claude plugin list --json` does
  not list `squadrn-core@inline` as enabled, `plugin.not_loaded` fails, whatever turned it
  off. Output doctor cannot read gives an info line, so a future format change does not
  fail every run.
- **The text output follows the spec's sample:**
  - `ok` lines only for the rows the sample shows: git, shims, versions, account, plugin.
  - Then the checks that need a session, under "Check inside a session".
  - Then the counts, and a `Run:` line for the first failure, or else the first warning.
- **Time budget.**
  - Each probe has a 2-second deadline.
  - Probes run in parallel, and the whole run is cut at 2.7 seconds.
  - A probe runs in its own process group, which is killed whole at its deadline.
- **The launcher's trial run** is `squadrn internal launch` with no arguments, which exits 0
  without starting anything. It runs only when `processWrapper` names this squadrn.

## Consequences

- The catalog and the spec tables gain 15 codes. `Check` gains two fields that stay out of
  the JSON: `Dir`, for the heading, and `Problem`, for the `errors` array.
- `Printer` gains `Run(e)` for the last line, and the `info` level is colored cyan.
- Scripts that treated exit 3 as "something failed" now also see it for warnings. No
  release had `sqd doctor` before, so nothing breaks.
- The two `.envrc` rows of review round 4 stay as history; ADR-0003 already overrides them.
