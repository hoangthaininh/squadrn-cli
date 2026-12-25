# 0071. sync owns its keys of Codex's config.toml, not the file

## Context

ADR 0021 kept a Codex account's `config.toml` as it was once it differed from what squadrn last wrote, since the
docs did not say whether Codex writes it. It does: codex-cli 0.171.0 and 0.180.0 add `[projects."<path>"]` when
a folder is trusted, and `[hooks.state]` when a hook is reviewed. So from the first session on, sync warned on
every run, and a new model in `[tier.codex]` never reached Codex.

## Decision

- **sync merges its keys into `config.toml`,** as it does for Claude's `settings.json` (ADR 0021, points 3 and 4):
  `model`, `sandbox_mode`, `approval_policy`, `cli_auth_credentials_store`,
  `sandbox_workspace_write.network_access` and the two `agents.default_subagent_*`. A key the user set or
  changed is kept with `apply.kept_key`, and the manifest holds one entry for each key.
- **The file is edited as text.** Comments, order and everything else stay byte for byte. The result is read
  back and must hold exactly the old values and the change; otherwise, or when a key is written in a form
  squadrn does not write (an inline table, a multi-line string), the file is kept with `apply.kept`.
- **A file that is not there is created whole,** laid out as before.
- **Files older versions wrote whole** have one manifest entry with their hash. Codex adds at the end, so when
  the beginning of the file still has that hash, every key in it is squadrn's and follows the profile. After
  any other edit only a key already holding the wanted value is taken over, and a different one is the user's.
- **Uninstall takes squadrn's lines out** and deletes the file only when nothing else is in it.
- `config.toml` that is not valid TOML is kept with `apply.kept`: Codex does not start on it, and
  `sqd doctor` says so.

`review.config.toml` and `agents/explorer.toml` stay files squadrn writes whole; Codex does not write them.

## Consequences

- Before, an account used once was never updated again. The next sync brings it up to date, and shows the keys in
  its plan first.
- A key the user deleted before this version is written again, once, since the old manifest did not record keys.
- An older squadrn keeps the file and warns, as it did.
- `FuzzTOMLDoc`, `TestReconcile_TOML*` and `sync_codex_config_keys` hold this.

## Rejected

- **`-c` overrides at launch.** They would not reach the Codex app or editors, and would hide the values.
- **Writing the file again from what was read.** It loses comments and order in a file people edit.

## Status

Accepted. Replaces point 2 of ADR 0021.
