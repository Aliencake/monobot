GO ?= go
GOLANGCI_LINT ?= golangci-lint
GOLANGCI_LINT_VERSION ?= v2.15.0

.PHONY: all tools fmt fmt-check test build lint verify run

all: verify

tools:
	$(GO) install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

fmt:
	@find cmd internal -type f -name '*.go' -exec gofmt -w {} +

fmt-check:
	@unformatted=$$(find cmd internal -type f -name '*.go' -exec gofmt -l {} +); \
	if [ -n "$$unformatted" ]; then \
		printf 'Files need gofmt:\n%s\n' "$$unformatted"; \
		exit 1; \
	fi

test:
	$(GO) test -race ./...

build:
	$(GO) build ./...

lint:
	@command -v "$(GOLANGCI_LINT)" >/dev/null 2>&1 || { \
		printf 'golangci-lint is missing from PATH; run make tools first\n' >&2; \
		exit 1; \
	}
	$(GOLANGCI_LINT) run ./...

verify: fmt-check test build lint

run:
	@set -a; . ./.env; set +a; $(GO) run ./cmd/monobot
