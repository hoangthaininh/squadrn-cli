GOVULNCHECK_VERSION := v1.10.0

.PHONY: check test build install-local verify

check:
	@unformatted="$$(gofmt -l .)"; if [ -n "$$unformatted" ]; then echo "gofmt needed:"; echo "$$unformatted"; exit 1; fi
	go mod tidy -diff
	go vet ./...
	golangci-lint run
	go run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) ./...
	$(MAKE) test

test:
	go test -race ./...

build:
	goreleaser build --snapshot --clean

install-local:
	go install ./cmd/squadrn
	@bin="$$(go env GOBIN)"; [ -n "$$bin" ] || bin="$$(go env GOPATH)/bin"; \
	if [ -e "$$bin/sqd" ] && [ ! -L "$$bin/sqd" ]; then \
		echo "warning: $$bin/sqd belongs to another program; installed as squadrn only"; \
	else \
		ln -sf squadrn "$$bin/sqd"; echo "installed $$bin/squadrn and $$bin/sqd"; \
	fi

verify:
	bash scripts/verify-assumptions.sh --out docs/verification.md
