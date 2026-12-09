# 0009. Use testscript for end-to-end CLI tests

## Context

The spec requires end-to-end CLI tests as `.txtar` scenarios in `testdata/script/`, run with
testscript from `github.com/rogpeppe/go-internal`. That module is not in the spec's dependency
table, and every dependency needs a recorded reason because squadrn runs next to agent
credentials.

## Decision

Add `github.com/rogpeppe/go-internal`, imported only from `_test.go` files. It brings
`golang.org/x/sys` and `golang.org/x/tools` as indirect requirements.

Writing our own scenario runner was rejected: it would duplicate a maintained tool used by the
Go project itself, and the spec's scenario list already assumes the testscript format.

## Consequences

- The module is never linked into the release binary; `go version -m` on a release build
  does not list it.
- `go.mod` and `go.sum` list it, so Dependabot and `govulncheck` cover it.
- The spec's dependency table should gain a test-only row for it.

## Status

Accepted, 2026-12-04, delegated by the project owner during the repository scaffolding work.
