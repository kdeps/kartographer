GO ?= go
GOLANGCI_LINT_VERSION = v2.16.0
GOVULNCHECK_VERSION = v1.11.0
# The lowest total coverage that CI accepts, in percent. Raise it when the
# coverage rises; do not lower it.
MIN_COVERAGE = 89

all: lint test

# Run the tests of every package.
test:
	$(GO) test ./...

# Run the packages that have goroutines, or that serve other processes, with the
# race detector. The others have none, and are slow with it.
race:
	$(GO) test -race ./cmd/kartographer-mcp ./graph/... ./knowledge ./lsp ./mcp ./notes ./search ./store

# Run the tests and check the coverage.
cover:
	$(GO) test -coverprofile=coverage.out ./...
	@$(GO) tool cover -func=coverage.out | awk '/^total:/ { sub("%", "", $$3); print "total coverage: " $$3 "%"; if ($$3 + 0 < $(MIN_COVERAGE)) { print "the minimum is $(MIN_COVERAGE)%"; exit 1 } }'

lint:
	$(GO) run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION) run ./...

# Check the dependencies for known vulnerabilities in code that is reachable.
vuln:
	$(GO) run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) ./...

fmt:
	$(GO) fmt ./...

.PHONY: all test race cover lint vuln fmt
