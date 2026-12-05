# 0018. The shim resolves again in another workspace

## Context

The shim sets `SQUADRN_SHIM_DEPTH`, and a shim that finds it set skips resolution (INV-8).
The variable stays in the agent's environment, as the spec asks. A shell or IDE started from
a session inherits it. When the user runs `cd` to another workspace there and starts
`claude`, the shim skips resolution and keeps the first workspace's account and settings.
After three such levels it stops with `internal.unexpected`. The `guard-workspace` hook
blocks the prompts of such a session (ADR 0017), but the user cannot start the right one
without leaving the shell. The owner approved the reset on 2026-12-05.

## Decision

1. In step 2, before the shim counts a hop, it loads the profile and resolves the current
   folder. When the folder belongs to a workspace whose name is not the inherited
   `SQUADRN_WORKSPACE`, the shim resolves from the start with depth 1, as for a new session.
2. The reset sets `SQUADRN_WORKSPACE` to the new workspace, so a version manager calling
   `claude` again in that folder is a nested hop, and a real loop still stops after three.
3. A folder outside every workspace never resets the depth. The outside branch leaves
   `SQUADRN_WORKSPACE` as it was, so a reset there would happen at every hop and a loop
   would never stop.
4. A profile that cannot be read keeps the hop nested, as before. The first shim already
   checked the profile, and a nested call is not the place to start failing.

## Consequences

- A shell opened from a session follows `cd` across workspaces, as a shell opened anywhere
  else does.
- A nested hop now reads the profile: two small files, the cost of resolution that the
  first shim pays already.
- Outside every workspace, a shell opened from a session still keeps the session's
  account variables, as in ADR 0015, item 10.
- Tests: `TestPlan_DepthResetsInAnotherWorkspace`, `TestPlan_DepthKeptOutsideEveryWorkspace`
  and `shim_depth_resets_in_another_workspace.txtar`.
- Spec sections updated: shim step 2, the anti-recursion rules and the ADR table.
