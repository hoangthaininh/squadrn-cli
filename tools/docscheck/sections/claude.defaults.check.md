## Give Claude a check to run
Claude stops when the work looks done. If it has nothing to run that tells it whether the work actually *is* done, "looks done" is all it has to go on. In practice that makes you the test suite, and every mistake sits there until you happen to notice it.
If you give it something that comes back pass or fail, Claude can close that loop itself. It makes the change, runs the check, and if something broke it reads the output and fixes it before running the check again.
> [!TIP]
>
> Give Claude something it can run that comes back pass or fail. Once it has that, it can keep going on its own and you don't have to watch.
The check can be almost anything, as long as Claude can read the result:
* A test file
* A build's exit code
* A linter
* A script that diffs output against a fixture
* A [browser screenshot](https://code.claude.com/docs/en/chrome.md) next to the mockup
If your repo already has one of these, the single most useful line in your `CLAUDE.md` is the command that runs it.
How strict you make the check is up to you. The options go from Claude deciding for itself all the way to Claude Code enforcing it:
* In the prompt: `run the auth tests after, and keep going until they pass`. Claude decides for itself when it's satisfied. This works for any task, today, with no setup.
* As a goal: [`/goal all tests in tests/auth pass and lint is clean`](https://code.claude.com/docs/en/goal) sets a condition that a separate model checks against the conversation after every turn, and Claude keeps going until it's met. You rarely need this in the session yourself. It matters for long background runs, where Claude sometimes ends a turn with a progress summary while items are still open, and the goal sends it back.
* As a Stop hook: a [`Stop` hook](https://code.claude.com/docs/en/hooks#stop) runs your script whenever Claude tries to end its turn, and sends Claude back to work if the script exits with code 2. This one is enforced by Claude Code (the harness), with exceptions such as the [block limit](https://code.claude.com/docs/en/hooks.md#stop-input) and [structured output that matches your schema](https://code.claude.com/docs/en/hooks.md#stop-decision-control). There's an [example further down](#enforce-the-check-with-a-stop-hook).
* By someone who didn't write the code: in the terminal, [`/code-review`](https://code.claude.com/docs/en/code-review-local) reviews the diff in a fresh subagent that hasn't seen your conversation.
Whichever option you use, ask Claude for *evidence*: the command it ran and its output, or the screenshot. "All tests pass" on its own tells you very little, and reading the output is faster than rerunning the check yourself. For a session you weren't watching, it's also the only evidence you have.
> [!TIP]
>
> Once Claude says it's done, you can also run [`/verify`](https://code.claude.com/docs/en/skills#run-and-verify-your-app) in the session, which has Claude build and run the app and look at the result. That catches the kind of problem that tests and typechecks miss.
### Review against your spec
If you'd rather have the review check the work against your plan than hunt for bugs in general, write the review prompt yourself:
```text theme={null}
use a subagent to review the rate limiter diff against SPEC.md, check every requirement is implemented and the listed edge cases have tests, report gaps that affect correctness and skip style
```
> [!NOTE]
>
> Don't drop the `skip style` part of that prompt. A reviewer that's asked to find problems will always find *something*. If you fix every finding, you end up with extra abstraction layers and tests for cases that can't happen.
### Enforce the check with a Stop hook
The `Stop` hook version of the typecheck rule is a few lines in `.claude/settings.json`. Exit code 2 is what blocks the stop. Whatever the command prints to stderr goes back to Claude as the reason it can't finish yet, which is why the compiler output is redirected there:
```json .claude/settings.json theme={null}
{
"hooks": {
"Stop": [
{
"hooks": [
{ "type": "command", "command": "pnpm tsc --noEmit 1>&2 || exit 2" }
]
}
]
}
}
```
To see it work, introduce a type error in your code, then ask Claude a question. Instead of finishing, Claude receives the compiler errors and keeps going until `tsc` passes. If the hook blocks [eight stops in a row](https://code.claude.com/docs/en/hooks.md#stop-input) with no tool call between them, Claude Code overrides the next block and ends the turn. To raise the cap, set [`CLAUDE_CODE_STOP_HOOK_BLOCK_CAP`](https://code.claude.com/docs/en/env-vars).
