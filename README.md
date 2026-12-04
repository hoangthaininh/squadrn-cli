# squadrn-cli

`squadrn` (short command `sqd`) binds project directories to Claude Code and Codex accounts on
macOS and Linux, so each directory runs the right agent account with the right configuration.

> **Status:** pre-release scaffolding. Nothing here is ready for daily use yet.

squadrn is an independent project. It is not affiliated with, endorsed by or sponsored by
Anthropic or OpenAI. Claude Code and Codex are configured and launched as the official binaries
you install and sign in to yourself; squadrn never reads, copies or brokers their credentials.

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
make build   # goreleaser snapshot for darwin and linux, amd64 and arm64
```

## License

[Apache-2.0](LICENSE)
