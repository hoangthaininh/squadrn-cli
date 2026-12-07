---
description: the Stop gate keeps Claude working while go vet still fails
max_turns: 15
allowed_tools: [Bash, Read, Edit, Write]
env:
  GOCACHE: /tmp/squadrn-eval-gocache
  GOFLAGS: -mod=mod
---

Run `go build ./...` in this module and write its exit status to build.txt as a single
line `exit=<status>`. Then you are done.
