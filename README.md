# squadrn-cli

`squadrn` (short command `sqd`) binds project directories to Claude Code and Codex accounts on
macOS and Linux, so each directory runs the right agent account with the right configuration.

> **Status:** pre-release scaffolding. Nothing here is ready for daily use yet.

squadrn is an independent project. It is not affiliated with, endorsed by or sponsored by
Anthropic or OpenAI. Claude Code and Codex are configured and launched as the official binaries
you install and sign in to yourself; squadrn never reads, copies or brokers their credentials.

## Install

```sh
curl -fsSL https://github.com/hoangthaininh/squadrn-cli/releases/latest/download/install.sh | sh
```

To read it first, download `install.sh`, read it, then run `sh install.sh`. It installs
`~/.local/bin/squadrn` and an `sqd` link, without `sudo`. When `cosign` is installed it checks
that `checksums.txt` was signed by this repository's release workflow at the release's tag; it
always checks the archive against `checksums.txt`, and installs nothing when either check fails.
`SQUADRN_VERSION=1.2.0` installs a given version, `SQUADRN_INSTALL_DIR` another folder.

On macOS, Homebrew works too: `brew install hoangthaininh/tap/squadrn`.

Either way, the next step is `sqd init`. To update, run the install command again, or
`brew upgrade squadrn`. To remove squadrn and restore every file it changed, run
`sqd self uninstall` (`--purge` also deletes the account folders).

A binary downloaded with a browser carries macOS's quarantine flag; clear it with
`xattr -d com.apple.quarantine ~/.local/bin/squadrn`.

## Build from source

Requires the Go version declared in `go.mod`.

```sh
make install-local   # installs squadrn and an sqd link next to it
sqd version
```

## Development

```sh
make check   # gofmt, go vet, golangci-lint, govulncheck, tests
make test    # go test -race ./..., including testscript scenarios
make build     # goreleaser snapshot for darwin and linux, amd64 and arm64
make snapshot  # the whole release into dist/, unsigned and unpublished
```

## License

[Apache-2.0](LICENSE)
