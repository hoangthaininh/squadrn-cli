## Review and trust hooks
Codex lists configured hooks before deciding which ones can run. Before a
non-managed hook can run, Codex requires you to review and trust the exact hook
definition. Codex records trust against the hook's current hash, so new or
changed hooks are marked for review and skipped until trusted.
Use `/hooks` in the CLI to inspect hook sources, review new or changed hooks,
trust hooks, or disable individual non-managed hooks. If hooks need review at
startup, Codex prints a warning that tells you to open `/hooks`.
Managed hooks from system, MDM, cloud, or `requirements.toml` sources are marked
as managed, trusted by policy, and can't be disabled from the user hook browser.
For one-off automation that already vets hook sources outside Codex, pass
`--dangerously-bypass-hook-trust` to run enabled hooks without requiring
persisted hook trust for that invocation.
