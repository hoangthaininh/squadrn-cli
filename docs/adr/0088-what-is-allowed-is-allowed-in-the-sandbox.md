# 0088. What is allowed is allowed in the sandbox

## Context

At `safety = "full"` squadrn turns on Claude Code's sandbox, and `toolchains` allows a few commands, such as `npm test` or
`go test`, to run without asking. Together they have a hole. A command may ask to run outside the sandbox
(`dangerouslyDisableSandbox`), which Claude Code otherwise reviews or asks about, and an allow rule answers that question too.
Claude can edit `package.json` and then run `npm test` outside the sandbox with nobody asked, so for such a workspace the sandbox
is optional.

A second gap is in what the sandbox hides. Claude Code hides the sign-in file of the account a session runs on, not those of the
other accounts squadrn keeps next to it (`accounts/claude/<name>/.credentials.json`).

Tried on 2027-01-02 on Linux with Claude Code 2.1.293 and 2.1.358 and a stand-in for the model; both versions agree unless noted:

| Tried | Result |
| --- | --- |
| `npm test` with the allow rule, asking to leave the sandbox | runs outside, no question, in `default` and `acceptEdits` |
| The same, with a hook that answers "ask" for it | asks on a terminal; `-p` refuses, and Claude reads why |
| The same hook, `npm test` in the sandbox | runs as before, no question |
| No allow rule, `npm test` in the sandbox | 2.1.293 runs it; 2.1.358 asks each time |
| Another account's sign-in file, `Read` tool and a sandboxed command | the tool asks; the command reads it |
| With the deny rule `Read(<accounts>/**/.credentials.json)` | both refused |
| `claude auth status` for an account whose file is hidden | `loggedIn: false`, as if signed out |

How much runs outside the sandbox matters for the choice. In squadrn's own sessions it was 1,131 of 1,534 commands: `gh`, `git` over
SSH, signed commits, tests that open sockets. Claude Code's setting that forbids it, `sandbox.allowUnsandboxedCommands = false`,
would stop all of them.

## Decision

At `full`, and only there:

- **A command that `toolchains` allows runs without asking in the sandbox only.** When it asks to leave, `guard-bash` answers "ask":
  a person decides on a terminal, also in auto mode, and in a script it is refused. The reason shown, to both:

  ```text
  squadrn allows npm test without asking only in the sandbox. Run it there, or let the user decide.
  ```

- It holds for each command in a line, so `cd api && npm test` counts.
- Everything else that leaves the sandbox stays as it is: Claude Code asks, or its classifier decides in auto mode. Rules you wrote
  yourself under `allow` stay yours, and [the profile](../profile.md) says that they answer for both.

At `full` and `basic`:

- **No session reads the sign-in file of an account of squadrn's,** its own or another. One deny rule covers the `Read` tool and
  sandboxed commands: `Read(<data>/accounts/**/.credentials.json)`, and the same for `auth.json` of Codex accounts.
- **squadrn says so instead of "signed out".** Where a sign-in file is there but may not be read, `sqd account list`,
  `account show`, `account login` and `doctor` say `cannot be checked from this session`, with no advice to sign in. That is already wrong
  today for the account of the session itself.

The spec stops calling the sandbox a boundary. Claude Code's docs say that it is not one. On Linux a hidden file is a device that even
looks readable, so squadrn looks at what kind of file it is, and never opens it.

## Consequences

- Claude can no longer leave the sandbox in silence through a test script. It still can with your consent, and through a rule of
  your own.
- Someone whose tests need to leave the sandbox every time, as for sockets or Docker, is asked every time. They can take the tool out
  of `toolchains`, so that Claude Code's own review decides, or set `safety = "basic"`.
- `gh`, `git push` and signed commits work as before.
- A sign-in file named in the rule shows the model one path pattern, and no account names.
- Commands that leave the sandbox with consent can read those files, as any program of yours can.
- squadrn relies on `permissionDecision: "ask"` and on `Read` rules reaching the sandbox. The daily compatibility run cannot check
  them, as both need a model; docscheck tracks the sections.
- Not tried: macOS, where sign-ins are in the Keychain, and the classifier of auto mode, which a stand-in cannot play. For auto mode
  the docs say a hook's "ask" goes to the prompt ([Hooks](https://code.claude.com/docs/en/hooks.md), "PreToolUse `ask` decisions in
  auto mode").

## Rejected

- **`sandbox.allowUnsandboxedCommands = false`**, which the plan of 2027-01-02 named. It closes the hole and stops `gh`, `git` over SSH and
  signed commits. People would go to `basic`, which has no sandbox at all.
- **The ask rule `Bash(dangerouslyDisableSandbox:true)`.** No code needed, but it asks for every command that leaves, in auto mode too:
  about three of four in the sessions above.
- **No allow rules at `full`**, as sandboxed commands ran without asking anyway. They no longer do: newer versions would ask at every
  test run.
- **`sandbox.autoAllowBashIfSandboxed = true` instead of them.** It lets every sandboxed command run without asking. That is the
  user's choice, not squadrn's.
- **Hiding sign-ins with `sandbox.credentials.files`.** It works for commands but not for the `Read` tool, and names every account.

## Status

Accepted. Adds to ADR 0022 and ADR 0080.
