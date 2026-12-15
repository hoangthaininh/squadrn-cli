# 0048. A bug report from `sqd doctor --report`

## Context

The bug report template and the troubleshooting guide ask for `sqd doctor --json`. That
output holds no secret, but it holds account and workspace names, folders that often name
a client, and sometimes an email or an organization. Each user has to find and replace them
by hand before posting in a public issue, and some will not.

## Decision

- **The flag.** `sqd doctor --report` runs the same checks and prints a Markdown report to
  stdout, ready to paste into an issue:
  - squadrn's version, the system (`GOOS/GOARCH`), the shell and terminal by name;
  - the profile, counted and never named: its schema, the Claude and Codex accounts, the
    workspaces, how many have a pool, how many use `pick = "least-used"`; or the code of
    the error that kept it from loading;
  - one table row per check (scope, level, area, code, message);
  - for each warning or failure, its code, what, why and the command that fixes it.
- **What it replaces, in every line:**
  - account names with `account-1`, `account-2`… and workspace names with `workspace-1`…,
    numbered by sorted name, so the same machine gives the same labels;
  - each workspace's folder, written whole or with `~`, with `<workspace-1 folder>`;
  - the home folder with `~`, the user name with `<user>`, the host name with `<host>`;
  - each workspace's `client`, and an organization a sign-in reported, with `<client>` and
    `<organization>`. doctor marks such a value on its check (`Check.Private`), since the
    profile cannot tell it;
  - anything shaped like an email with `<email>`, and like a token (Anthropic, OpenAI,
    GitHub, Slack, AWS keys, JWTs) with `<redacted>`. doctor never reads a secret (INV-6),
    so this only guards against a value pasted into the wrong field.
- **Whole words only.** A name is replaced only where it does not touch a letter, digit,
  hyphen or underscore, so a workspace `work` leaves `network` alone. A folder is replaced
  only where a longer path does not continue it, so `~/work` leaves `~/workshop` alone.
- **Exit code.** It exits 0 whatever the checks found: the report is the output asked for.
  `--report` with `--json` is a usage error.
- **What it is not.** It opens no connection, writes no file, and posts nothing.
- **The template.** The bug report template and the troubleshooting guide ask for the report
  instead of the JSON.

## Consequences

- Most reports can be posted as printed. The first line still asks the user to read it: a
  name the profile does not hold, such as a sibling folder `~/clients/acme-old` next to a
  workspace `~/clients/acme`, is not known to be private and stays.
- New doctor messages that carry a value from outside the profile must mark it in
  `Check.Private`.

## Rejected

- **Uploading the report, or opening the issue from the CLI.** It would need a token and a
  network call, for a step a person does in seconds.
- **Hashing names instead of numbering them.** A short hash of a short name can be reversed
  by guessing, and numbers read better.

## Status

Accepted.
