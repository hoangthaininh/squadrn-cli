# Changelog

Each release's notes are on its GitHub release page:
<https://github.com/hoangthaininh/squadrn-cli/releases>.

The notes are generated when a release is built, so this file does not repeat them. Each one
lists:

- the Claude Code and Codex versions the release was tested with, and the ceiling for each. A
  newer version below the ceiling is accepted without a warning. With an older version than
  the tested range, or one at the ceiling or past it, `sqd sync` stops until you pass
  `--force`, and `sqd doctor` warns;
- the sections of the official agent docs squadrn relies on that changed since the previous
  release;
- the changes since the previous release, grouped as breaking changes, features, fixes,
  performance and documentation, from the commit messages.

Tags with a pre-release part, such as `v0.1.0-rc.1`, are pre-releases for testing. GitHub
does not mark them as the latest release, so the install script and Homebrew install only
stable releases. To try one, set `SQUADRN_VERSION`, as its notes show.

Releases follow [semantic versioning](https://semver.org). Before 1.0, a minor version may
change commands, flags, output or file formats; its notes list each such change under
breaking changes.
