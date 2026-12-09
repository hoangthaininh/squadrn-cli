# Security policy

squadrn runs before every Claude Code and Codex session on your machine and decides which
account it uses, next to the agents' sign-ins. Security reports are welcome and handled first.

## Report a vulnerability

Report privately through GitHub Security Advisories:
<https://github.com/hoangthaininh/squadrn-cli/security/advisories/new>.

Do not open a public issue, discussion or pull request for a vulnerability before a fix is
released. Include the squadrn version (`sqd version`), your OS, the steps to reproduce, and
what an attacker gains. Leave out real secrets and sign-in tokens; a placeholder is enough.

squadrn is maintained by one person on a best-effort basis. Each report is acknowledged in
the advisory, and you are kept informed there until a fix is released. With your agreement,
you are credited in the advisory and the release notes.

## Supported versions

Fixes go into the newest release only. During 0.x there are no backports: update with the
install command or `brew upgrade squadrn`.

## In scope

- The shim: choosing the workspace and account, the environment it sets and removes, the
  arguments it adds, and finding the real agent binary.
- The launcher (`squadrn internal launch`) and the hooks of the core plugin
  (`guard-bash`, `guard-workspace`, the gate).
- `sqd sync` and every command that writes files: the settings it writes, backups and the
  manifest, and `sqd self uninstall`.
- Secrets: resolving references, `apiKeyHelper`, and any path where a secret value could reach
  disk, logs, output or process arguments.
- The profile: checks on `sqd profile pull` and `sqd init --profile <url>` (data-only files,
  rewritten history, signatures).
- The release: `install.sh`, checksums and their cosign signature, the Homebrew cask.

## Out of scope

- Vulnerabilities in Claude Code, Codex or their extensions; report them to Anthropic or
  OpenAI.
- What a profile you chose to trust tells squadrn to do, such as a gate command that the
  profile's owner wrote. The profile is reviewed when pulled; its commands run as you.
- Running an agent with `SQUADRN_DISABLE=1`, by its full path, or from an editor not set up
  with `sqd ide`: these go around squadrn by design (see the README's known limits).
- Attacks that need control of your user account or your shell startup files.

## How releases are protected

Releases are built only in CI from a tag. `checksums.txt` is signed with cosign (keyless,
tied to this repository's release workflow), and `install.sh` refuses an archive whose
checksum does not match. GitHub Actions are pinned to commit SHAs, dependencies are kept up to
date by Dependabot, and `govulncheck` runs on every commit.
