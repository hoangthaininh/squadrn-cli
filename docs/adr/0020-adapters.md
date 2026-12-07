# 0020. Adapters: where they live, what they receive, and samples that are whole files

## Context

The adapters milestone adds `Detect`, `Plan`, `Login` and `Status` to the Claude Code and
Codex adapters. It also adds the version ranges and toolchain presets to `compat`, the two
core skills, and the full `sqd version`. Building it showed seven points where the spec
could not be followed as written, or left an observable behavior open:

- **`agent.All()`.** `agent` cannot import `agent/claude` and `agent/codex`: they import
  `agent`, so that is a cycle. A list filled from `init()` would be global state, which the
  spec rules out. Besides, the adapters need inputs to be built, so a function with no
  arguments cannot build them.
- **`Plan(a, p)` lacks inputs.** It needs absolute paths (home, the stable `squadrn`
  binary) and the profile's `AGENTS.md`. `Detect` needs to find the real agent past the
  shims, and the code that does this lives in `shim`, which imports `agent`.
- **Samples mix notes into the files.** The Codex samples carry Vietnamese notes inside the
  code blocks. The workspace-layer sample shows only part of the file, and it disagrees with
  the sample profile: it says "Max", while `acme` uses a Team account and sets
  `model = "sonnet"`, `advisor = "opus"` and `effort = "high"`. No output could match these
  samples byte for byte.
- **No `Explore.md` sample.** The docs also say a subagent's identity comes from its `name`
  field, not from the file name.
- **A profile without `[tier.codex]`.** The table is optional, but the Codex samples always
  name models.
- **Install method.** `sqd version` must print the update command for how squadrn was
  installed, but the spec gives no rule to tell.
- **Dependency rule.** `agent/claude` and `agent/codex` already used `agent` and `xdg`, and
  now need `compat` and `msg`. `profile` needs `compat` to read the model and toolchain
  lists.

The owner approved these decisions on 2026-12-07.

## Decision

1. **`workspace.Machine.Adapters()` replaces `agent.All()`.** It returns claude, then
   codex. `workspace` already builds both adapters for the shim.
2. **`agent.Host` is passed to the adapter constructors.** It holds:
   - `Home`;
   - `Binary`, the stable path found on PATH;
   - `Instructions`, the profile's `AGENTS.md`;
   - `Environ`;
   - `Find`, which locates the real binary past the shims.

   The caller gathers them, so `Plan` stays a pure function and keeps the spec's signature.
   The shim leaves `Host` empty. `agent` also gets:
   - the shared command runner: `Locate`, `Detect`, `Probe`, `Interact`;
   - `Apply`, which `workspace.Apply` now calls.
3. **Every config sample in the spec is a whole file, and tests compare byte for byte:**
   - Codex `config.toml`, `review.config.toml` and `agents/explorer.toml`;
   - the workspace layer of `acme`;
   - `Explore.md`.

   Notes moved out of the code blocks into prose. Each generated TOML file starts with
   `# Managed by squadrn. Regenerate with: sqd sync`. The tests read the sample profile and
   each sample from `docs/spec.md`, so code and spec cannot drift apart.

   The account's `settings.json` keys are compared as JSON values, not bytes. Sync merges
   them into a file the user may have edited, so squadrn does not control its layout.
4. **`Explore.md`:**
   - `name: Explore`;
   - the plan's `fast` model;
   - `effort: low`;
   - `disallowedTools: Edit, Write, NotebookEdit`, read-only like the built-in;
   - one read-only instruction.
5. **Without `[tier.codex]`, no `model` or `default_subagent_model` line is written**, so
   Codex uses its own default. Every other key stays.
6. **Install method:**
   - `homebrew` when the binary, links resolved, lies in a `Cellar/squadrn/` folder;
   - `installer` for any other build with a version in ldflags;
   - `source` for a build without one (`go install`, `go build`). A source build gets no
     update line.
7. **The dependency rule:**
   - `agent/claude` and `agent/codex` use `agent`, `profile`, `secret`, `state`, `compat`,
     `msg`, `xdg`;
   - `profile` uses `compat`, `msg`, `secret`, `xdg`.

## Consequences

- **Facts checked on real binaries,** with temporary config dirs, fake keys and no
  account's credentials read:
  - Claude Code 2.1.337:
    - `claude auth status` prints JSON and exits 1 when not signed in;
    - `authMethod` is `none`, `api_key` (`ANTHROPIC_API_KEY`), `api_key_helper`, or
      `oauth_token` for a `setup-token` and also for WIF variables.

    Status maps `oauth_token` to `wif` for a `wif` account and to `subscription` otherwise.
    `claude.ai` comes from the CLI reference.
  - codex-cli 0.171.0:
    - `codex login status` writes to stderr, with stdout empty: `Not logged in` with exit 1,
      or `Logged in using ChatGPT`;
    - an API key gives `API key configured - <masked key>`. Status reads only the start of
      the first line and never shows it.
  - `codex login --with-api-key` reads the key from stdin, and Login gives it there,
    never in an argument.
- **Codex docs:**
  - a profile is a `<name>.config.toml` file; from 0.134.0, `--profile` no longer reads
    `[profiles.<name>]`;
  - a custom agent needs `name`, `description` and `developer_instructions`.

  Both match the samples.
- **Not applied yet:** `Plan` returns only `create` changes, one per JSON key and one per
  list element (`permissions.deny[]`). Sync chooses create, modify or delete against the
  manifest. `state.Plan.Apply` does not apply JSON keys or links yet; that is the sync
  milestone.
- **Moved to the sync milestone:** machine-wide writes (`core/<version>`,
  `~/.agents/skills/squadrn-*`) go to sync's machine plan, so two accounts never plan the
  same path.
- **Spec sections updated:**
  - the dependency rule;
  - the `agent` and `workspace` contracts;
  - the model rule of the profile;
  - "Cấu hình agent theo workspace" (full workspace sample);
  - the Claude adapter (`Explore.md` sample, authMethod mapping);
  - "Mẫu cấu hình do sync sinh";
  - Codex "Kiểm chứng";
  - the plain strings table (`version.tested`);
  - "Homebrew và cập nhật";
  - the ADR table.
