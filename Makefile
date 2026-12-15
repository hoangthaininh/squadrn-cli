GOVULNCHECK_VERSION := v1.10.0
ACTIONLINT_VERSION := v1.7.12
ZIZMOR_VERSION := 1.33.1

.PHONY: check lint lint-workflows test cover bench latency eval build snapshot install-local verify schema docscheck docs release-notes release

check: lint test

lint:
	@unformatted="$$(gofmt -l .)"; if [ -n "$$unformatted" ]; then echo "gofmt needed:"; echo "$$unformatted"; exit 1; fi
	go mod tidy -diff
	go vet ./...
	golangci-lint run
	go run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) ./...

# The GitHub workflows: actionlint for syntax and expressions, zizmor for security. CI runs
# it; locally it needs uv (for uvx).
lint-workflows:
	go run github.com/rhysd/actionlint/cmd/actionlint@$(ACTIONLINT_VERSION)
	uvx zizmor@$(ZIZMOR_VERSION) --offline .github/workflows

# Tests mostly wait on the processes they start (testscript runs sqd and fake agents), so
# more of them run at once than there are CPUs; on CI this took cmd/squadrn from 95 s to 34 s.
TEST_PARALLEL ?= 16

test:
	go test -race -parallel $(TEST_PARALLEL) ./...

# docs/reference from the command tree, one page per command; make test fails when it drifts.
docs:
	go test ./internal/cli -run TestReference_MatchesHelp -update

# The JSON Schema of squadrn.toml, from the profile types; make test fails when it drifts.
schema:
	go test ./internal/profile -run TestSchema_MatchesTypes -update

# Coverage of every package from every test, testscript children included.
cover:
	@go test -race -parallel $(TEST_PARALLEL) -coverpkg=./... -coverprofile=coverage.out ./... >coverage.log; status=$$?; \
		grep -v '^ok' coverage.log; exit $$status
	bash scripts/check-coverage.sh coverage.out

# Hot-path benchmarks against BASE, failing when one is more than 20% slower.
BASE ?= origin/main
bench:
	bash scripts/bench-compare.sh $(BASE)

# Whole-process latency of the shim and the hook from spawn; BUDGET in ms fails when over it.
RUNS ?= 500
BUDGET ?=
latency:
	bash scripts/shim-latency.sh $(RUNS) $(BUDGET)

# The top of the release notes release.yml builds for TAG, such as make release-notes TAG=v0.1.0-rc.1.
release-notes:
	@test -n "$(TAG)" || { echo "usage: make release-notes TAG=v0.1.0"; exit 2; }
	@go run ./tools/releasenotes -tag $(TAG) && echo

# The pull request of the next release, computed from CHANGELOG.md; VERSION=v0.3.0-rc.1 picks
# one. Merging it tags the merge commit and starts the release (release-tag.yml).
release:
	VERSION=$(VERSION) bash scripts/release.sh

# The docs sections squadrn depends on, compared with the live docs (tools/docscheck).
docscheck:
	go run ./tools/docscheck

# The core plugin's eval suite with each model; every run is billed model usage.
eval:
	bash scripts/eval.sh

build:
	goreleaser build --snapshot --clean

# The whole release into dist/ (archives, checksums.txt, SBOMs, the Homebrew cask), published
# nowhere. Signing is keyless in release.yml only: a snapshot has no workflow identity.
snapshot:
	goreleaser release --snapshot --clean --skip=sign

install-local:
	go install ./cmd/squadrn
	@bin="$$(go env GOBIN)"; [ -n "$$bin" ] || bin="$$(go env GOPATH)/bin"; \
	if [ -e "$$bin/sqd" ] && [ ! -L "$$bin/sqd" ]; then \
		echo "warning: $$bin/sqd belongs to another program; installed as squadrn only"; \
	else \
		ln -sf squadrn "$$bin/sqd"; echo "installed $$bin/squadrn and $$bin/sqd"; \
	fi

verify:
	bash scripts/verify-assumptions.sh
