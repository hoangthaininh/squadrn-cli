# 0059. The installer does not go back by itself, and sqd version names both channels

## Context

ADR 0052 made `stable`, about a week behind, the default of `install.sh`. Two things followed for
a user of the `latest` channel:

- `install.sh` with no argument replaced a newer squadrn with the older stable release and said
  only `Installed squadrn 0.3.1`. On the day 0.5.0 shipped, stable was 0.3.1.
- `sqd version` printed exactly that command under `Update with:`, because a binary from the script
  does not know its channel. ADR 0052 noted this; following the hint removed fixes.

## Decision

- **`install.sh` never replaces a newer squadrn with a channel's release.** Before it downloads
  anything, it reads the version of the `squadrn` in the install folder, the file it would replace.
  When that is newer, it changes nothing and exits 1:

  ```
  error: squadrn 0.5.0 in /home/you/.local/bin is newer than 0.3.1, the stable release; nothing was installed
  To install the newest release, run:
    curl -fsSL https://github.com/hoangthaininh/squadrn-cli/releases/latest/download/install.sh | sh -s latest
  To go back to 0.3.1, run:
    curl -fsSL https://github.com/hoangthaininh/squadrn-cli/releases/latest/download/install.sh | SQUADRN_VERSION=0.3.1 sh
  ```

  With the `latest` channel, as over a local build of a coming version, only the second command is
  shown.
- **`SQUADRN_VERSION` installs any version**, older ones included: naming it is the consent.
- Versions compare by their three numbers. The same version, and a pre-release of it, are replaced
  as before. A file that is not a squadrn naming a version is replaced as before.
- **`sqd version`** prints two lines for a release from the script, in place of `Update with:`:

  ```
  Update from the latest channel: curl -fsSL …/install.sh | sh -s latest
  Update from the stable channel: curl -fsSL …/install.sh | sh
  ```

  Homebrew installs, pre-releases, builds from source and `--json` are unchanged.

## Consequences

- The hint in 0.5.0 and earlier downloads `install.sh` from the newest release, so once a release
  carries this script, those users are refused instead of taken back.
- A script that runs the default installer on a machine that has `latest` now fails there; it
  names the channel or a version.
- The installer runs one installed program, `squadrn version` in its own folder, with no input. It
  still runs nothing else it finds, such as another `sqd` on `PATH`.
- Observable: a new refusal of `install.sh`, two lines of `sqd version`. Tests:
  `TestInstall_NeverDowngradesByItself`, `TestUpdateLines`.

## Rejected

- **Exiting 0 with a note.** The version asked for was not installed; a script must see that.
- **Asking.** The script usually comes through a pipe, so it has no input to read an answer from.
- **Recording the channel at install time.** One more file to keep right, missing from every install
  so far; reading the version covers them all.
- **Looking up the stable version in `sqd version`.** The command opens no network connection.

## Status

Accepted. Changes the update hint of ADR 0052.
