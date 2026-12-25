#### Set up sign-in with company accounts
If developers reach your gateway through `ANTHROPIC_BASE_URL` and it accepts tokens from your identity provider, they can sign in to it with their company accounts instead of a gateway key. This works with Microsoft Entra ID, Okta, and other OpenID Connect providers that don't require a client secret. Requires Claude Code v2.1.347 or later.
To set up the sign-in, follow these steps:
**1. Register Claude Code with your identity provider**
Register Claude Code as a native or public client, and copy the client ID. If you already registered a client for Claude Desktop, register another one for Claude Code so that you can turn off each app's sign-in separately.
**2. Choose who can sign in**
Assign the application to the users or groups who can use your gateway. Microsoft Entra ID lets everyone in your tenant sign in until you [restrict the application](https://learn.microsoft.com/entra/identity-platform/howto-restrict-your-app-to-a-set-of-users).
**3. Add the redirect address**
Add the address that your identity provider sends developers back to after they sign in:
* **Microsoft Entra ID**: under **Mobile and desktop applications**, add `http://127.0.0.1/gateway-sign-in/callback`. If the portal refuses the address, add it in the app manifest as a redirect URI for a public client
* **Okta, or another provider that requires an exact port**: choose a port, such as `53180`, and add `http://127.0.0.1:53180/gateway-sign-in/callback`
**4. Have your gateway check each token**
Have your gateway check the signature, issuer, expiry, and audience, the `aud` claim, of every token from your identity provider. To keep out tokens issued for other applications, accept only these audiences:
* **ID token**: Claude Code's client ID, or Claude Desktop's if the gateway serves both
* **Access token**, if you switch to one under **Choose which token to send**: the audience assigned to your gateway
**5. Write the sign-in settings**
To point Claude Code at your gateway and identity provider, set the gateway's address and [`inferenceIdpOidc`](https://code.claude.com/docs/en/settings-reference#inferenceidpoidc), as in this example:
```json managed-settings.json theme={null}
{
"env": {
"ANTHROPIC_BASE_URL": "https://llm-gateway.example.com"
},
"inferenceIdpOidc": {
"clientId": "YOUR_CLIENT_ID",
"issuer": "https://YOUR_ORG.okta.com",
"redirectPort": 53180
}
}
```
For Microsoft Entra ID, omit `redirectPort` and set `issuer` to `https://login.microsoftonline.com/YOUR_TENANT_ID/v2.0`.
**6. Choose which token to send**
Claude Code sends the gateway an ID token in the `Authorization: Bearer` header. If your gateway needs an access token, add [`bearerTokenType` and `scopes`](https://code.claude.com/docs/en/settings-reference#inferenceidpoidc) to `inferenceIdpOidc`, and have the gateway check for its own audience.
**7. Deploy the sign-in settings**
To turn on the sign-in, deploy the settings in one [managed settings file or device-wide MDM policy](https://code.claude.com/docs/en/managed-settings.md#delivery-mechanisms). These cases decide which:
* **If you already have a device-wide MDM policy for Claude Code**: add them to it, because Claude Code then reads `inferenceIdpOidc` only from there
* **If you use a [policy helper](https://code.claude.com/docs/en/settings-reference.md#policyhelper)**: add them to the MDM policy or managed settings file that names it
**8. Tell developers how to sign in**
On each computer, developers sign in as follows:
* **Terminal**: run `claude`, then run `/login` if the sign-in screen doesn't open by itself. Press Enter, and sign in on the page that opens in the browser
* **VS Code**: send a message. On the sign-in screen that opens, click **Cloud gateway**, then **Sign in**
Use different settings on the following machines:
* **CI runners, [self-hosted runners](https://code.claude.com/docs/en/self-hosted-environments), and other machines where nobody can sign in**: omit `inferenceIdpOidc`. For CI runners, set a [credential](https://code.claude.com/docs/en/llm-gateway-connect.md#configure-each-surface) in its place.
* **Machines with a Claude Code version before v2.1.347**: keep the credential they use now, such as an [`apiKeyHelper`](https://code.claude.com/docs/en/settings-reference#apikeyhelper), until they update. Earlier versions ignore `inferenceIdpOidc`.
**Checkpoint**: have a developer sign in and run `/status`. The `Gateway sign-in` line names their account.
