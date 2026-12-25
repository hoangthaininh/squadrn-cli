# 0075. guard-bash: fewer false alarms, and what it missed

## Context

guard-bash was run on 44 everyday commands and on 17 destructive ones or ones that show a secret. It
stopped work nobody needs protection from: `cat .env.example`, `cp .env.example .env` and deleting one's own
branch after its pull request. It let through `rm -rf .git`, `rm -rf ..`, `cat ~/.ssh/id_rsa`,
`cat ~/.aws/credentials` and `terraform destroy`. A guard that cries wolf is one people turn off.

## Decision

Passes now:

- **Templates of `.env`:** a name that ends in `.example`, `.sample`, `.template` or `.dist`.
- **The target of `cp`,** which is written and not read: `cp .env.example .env`. `cp .env /tmp/x` is still blocked.
- **Deleting branches of one's own** with `--delete`, `-d` or `:branch`: each name is known, and none is a tag, a
  release's or one others build on (`main`, `master`, `develop`, `staging`, `production`, `release/…`, `gh-pages`
  and the like). `--mirror` and `--prune` stay blocked. Narrows ADR 0029.

Blocked now:

- **`rm -r` of a `.git` folder, or of a parent folder** (`..`, `../*`): the history of a repository may be nowhere
  else. Folders inside `.git` and beside the current one are not.
- **Reading a private SSH key or a saved sign-in:** `id_rsa`, `id_dsa`, `id_ecdsa` and `id_ed25519`; `.netrc`,
  `.pgpass`, `.git-credentials`, `.credentials.json`; the files of the AWS, Docker, Kubernetes, GitHub, Google Cloud
  and Codex command lines. Public keys, `known_hosts` and `~/.ssh/config` pass.
- **`destroy` of `terraform`, `tofu`, `terragrunt`, `pulumi` and `cdk`,** and `apply -destroy`; `plan -destroy` passes.

Unchanged, with a better text: **`env | grep NODE`** also prints `NODE_AUTH_TOKEN`, so no pattern makes the whole
environment safe to print. The reason now says to use `printenv NAME`.

## Consequences

- The Read tool still refuses every `.env*` file, templates too: Claude Code's deny rules have no exceptions.
- It stays a net against mistakes: a command hidden in base64 or in a Python string passes.
- Claude Code's sandbox hides most of `~/.ssh` on its own, where it runs (ADR 0074).
- `TestGuardBash_Balance` holds both lists.

## Status

Accepted. Changes ADR 0029 (deleting remote branches) and ADR 0036 (which files count as secret).
