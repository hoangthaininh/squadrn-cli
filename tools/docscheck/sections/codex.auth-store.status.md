### Check authentication or sign out
<ContentModeSwitch group="codex-surface" id="web">
Open the profile menu to confirm the active account and workspace. To end the
ChatGPT web session in that browser, select **Log out**.
</ContentModeSwitch>
<ContentModeSwitch group="codex-surface" id="app">
Open the profile menu to see the active account or API key status. Select
**Log out** to clear the current credentials.
</ContentModeSwitch>
<ContentModeSwitch group="codex-surface" id="cli">
Run `codex login status` to see the active authentication method. For stored
authentication, run `codex logout` to clear the current credentials. When
the process selects workload identity, Codex rejects `codex login` and
`codex logout` because the process environment controls authentication.
</ContentModeSwitch>
<ContentModeSwitch group="codex-surface" id="ide">
Open the profile menu to see the active account or API key status. Select
**Log out** to clear the current credentials.
</ContentModeSwitch>
<ContentModeSwitch group="codex-surface" ids="app,cli,ide">
